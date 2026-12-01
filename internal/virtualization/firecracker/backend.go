// Package firecracker launches only jailed microVMs. No container/unjailed fallback.
package firecracker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/MosetiReagan/runstead/internal/artifacts"
	"github.com/MosetiReagan/runstead/internal/networking"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/internal/storage"
	"github.com/MosetiReagan/runstead/internal/syncutil"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

type Config struct {
	Root              string                 `json:"root"`
	Manifest          string                 `json:"manifest"`
	UID               int                    `json:"uid"`
	GID               int                    `json:"gid"`
	CgroupParent      string                 `json:"cgroup_parent"`
	Network           *networking.Config     `json:"network,omitempty"`
	ArtifactPublisher string                 `json:"artifact_publisher,omitempty"`
	ManifestSignature string                 `json:"manifest_signature,omitempty"`
	Templates         map[string]ImageConfig `json:"templates,omitempty"`
	ReserveDiskSpace  bool                   `json:"reserve_disk_space,omitempty"`
	ReleaseLock       string                 `json:"release_lock,omitempty"`
}
type Backend struct {
	cfg        Config
	manifest   artifacts.Manifest
	stateDir   string
	bootID     string
	lock       *os.File
	network    *networking.Manager
	operations syncutil.Keyed
	guestsMu   sync.RWMutex
	identityMu sync.Mutex
	guests     map[string]*protocol.Client
	templates  map[string]string
	images     map[string]artifacts.Manifest
	imagesMu   sync.RWMutex
	published  map[string]string
}

func validBinary(name string) bool {
	switch name {
	case "", ".", "..", ".host-state", "kernel", "rootfs.ext4", "dev", "run", "sys", "old_root",
		"api.sock", "vsock.sock", "bootstrap.raw":
		return false
	}
	return filepath.Base(name) == name
}

func New(c Config) (*Backend, error) {
	if runtime.GOARCH != "amd64" || os.Geteuid() != 0 {
		return nil, errors.New("Jailer provisioning requires linux/amd64 and authorized root context")
	}
	maxIdentityBase := int64(1<<32 - 1 - identityCount)
	if !filepath.IsAbs(c.Root) || filepath.Clean(c.Root) != c.Root {
		return nil, errors.New("backend.root must be an absolute, clean directory")
	}
	if c.UID < 1 || int64(c.UID) > maxIdentityBase {
		return nil, errors.New("backend.uid must reserve a nonzero 65536-ID range")
	}
	if c.GID < 1 || int64(c.GID) > maxIdentityBase {
		return nil, errors.New("backend.gid must reserve a nonzero 65536-ID range")
	}
	if !validCgroupParent(c.CgroupParent) {
		return nil, errors.New("backend.cgroup_parent must identify a delegated relative cgroup")
	}

	m, templates, images, e := loadTemplates(c)
	if e != nil {
		return nil, e
	}
	if c.ReleaseLock != "" {
		if err := protectArtifact(c.ReleaseLock); err != nil {
			return nil, err
		}
		release, err := artifacts.ReadReleaseLock(c.ReleaseLock)
		if err != nil {
			return nil, err
		}
		if err := release.Verify(m, time.Now()); err != nil {
			return nil, err
		}
	}
	if !validBinary(filepath.Base(m.Artifacts["firecracker"].Path)) {
		return nil, errors.New("Firecracker executable name collides with a jail path")
	}
	if err := validateSocketPaths(c.Root, filepath.Base(m.Artifacts["firecracker"].Path), strings.Repeat("0", 32)); err != nil {
		return nil, err
	}
	stateDirectory := filepath.Join(c.Root, ".host-state")
	network, err := networking.NewManager(filepath.Join(stateDirectory, "network"), c.Network)
	if err != nil {
		return nil, err
	}
	lock, bootID, err := openSupervisor(stateDirectory)
	if err != nil {
		return nil, err
	}
	return &Backend{
		cfg: c, manifest: m, templates: templates, images: images, published: map[string]string{}, stateDir: stateDirectory, lock: lock,
		bootID: bootID, network: network, guests: map[string]*protocol.Client{},
	}, nil
}

func (b *Backend) Close() error { return b.lock.Close() }

func copyFile(src, dst string, mode os.FileMode) error {
	s, e := os.Open(src)
	if e != nil {
		return e
	}
	defer s.Close()
	d, e := os.CreateTemp(filepath.Dir(dst), ".stage-*")
	if e != nil {
		return e
	}
	defer os.Remove(d.Name())
	defer d.Close()
	if e = d.Chmod(mode); e != nil {
		return e
	}
	_, e = io.Copy(d, s)
	if e == nil {
		e = d.Sync()
	}
	ce := d.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	if e = os.Link(d.Name(), dst); e != nil {
		return e
	}
	return storage.SyncDirectory(filepath.Dir(dst))
}

func (b *Backend) Start(ctx context.Context, m api.Machine) (guest *protocol.Client, err error) {
	if !security.ID(m.ID) {
		return nil, errors.New("invalid machine ID")
	}
	if err := validateSocketPaths(b.cfg.Root, b.binary(), m.ID); err != nil {
		return nil, err
	}
	release, err := b.operations.Lock(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	defer release()
	r, err := b.readReceipt(m.ID)
	existing := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	digest, image, err := b.selectImage(m.Tenant, m.Template, r.ImageID, existing)
	if err != nil {
		return nil, err
	}
	if !existing {
		if err = b.checkLegacyJail(m.ID); err != nil {
			return nil, err
		}
		r, err = b.reserveIdentity(m.ID)
	}
	if err != nil {
		return nil, err
	}
	if r.JailBase != b.binary() {
		return nil, errors.New("configured Firecracker executable name differs from the machine's recorded jail basename")
	}
	fd, err := b.process(r)
	if err != nil {
		return nil, err
	}
	if fd != nil {
		fd.Close()
		return nil, errors.New("VMM already active")
	}
	if err = b.stopLocked(ctx, m.ID); err != nil {
		return nil, err
	}
	uid, gid := r.UID, r.GID
	r = receipt{UID: uid, GID: gid, JailBase: r.JailBase, ImageID: digest}
	if err := b.saveReceipt(m.ID, r); err != nil {
		return nil, err
	}
	r.CgroupParent = b.cfg.CgroupParent
	r.RotatingToken = true
	r.LiveResize = true
	jail := b.jail(m.ID)
	if e := os.MkdirAll(filepath.Dir(jail), 0700); e != nil {
		return nil, e
	}
	if e := trustedDirectory(filepath.Dir(jail)); e != nil {
		return nil, e
	}
	if e := os.Mkdir(jail, 0700); e != nil && !errors.Is(e, os.ErrExist) {
		return nil, e
	}
	if info, e := os.Lstat(jail); e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, errors.New("invalid machine jail directory")
	}
	if e := os.Chown(jail, uid, gid); e != nil {
		return nil, e
	}
	kernel, e := b.stageArtifact(jail, "kernel", image.Artifacts["kernel"].Path, 0400)
	if e != nil {
		return nil, e
	}
	disk := b.Disk(m.ID)
	diskLimit := int64(m.Resources.DiskGB) << 30
	if _, e = os.Lstat(disk); errors.Is(e, os.ErrNotExist) {
		e = storage.CloneDisk(ctx, image.Artifacts["rootfs"].Path, disk, diskLimit, b.cfg.ReserveDiskSpace)
	} else if e == nil {
		e = storage.SizeDisk(disk, diskLimit, b.cfg.ReserveDiskSpace)
	}
	if e != nil {
		return nil, e
	}
	for _, p := range []string{kernel, disk} {
		if e = os.Chown(p, uid, gid); e != nil {
			return nil, e
		}
	}
	tokenBytes := make([]byte, 32)
	if _, e = rand.Read(tokenBytes); e != nil {
		return nil, e
	}
	token := hex.EncodeToString(tokenBytes)
	defer func() {
		if err != nil {
			rollback, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			err = errors.Join(err, b.stopLocked(rollback, m.ID))
		}
	}()
	network, e := b.network.Prepare(ctx, m.ID, uid, m.Ports)
	if e != nil {
		return nil, e
	}
	bootstrap := protocol.Bootstrap{Version: protocol.Version, Token: token, GrowRoot: true, RotatingToken: r.RotatingToken}
	if network != nil {
		bootstrap.Network = network.GuestNetwork()
	}
	if e = stageBootstrap(jail, bootstrap, uid, gid); e != nil {
		return nil, e
	}
	args, limits := b.jailerArguments(m, uid, gid, network)
	child, e := b.launch(m.ID, r, token, args)
	if e != nil {
		return nil, e
	}
	defer func() {
		if err != nil {
			child.output.log(m.ID, "startup-failed-before-rollback", err, nil)
		}
	}()
	apiPath := filepath.Join(jail, "api.sock")
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for {
		if _, e = os.Stat(apiPath); e == nil {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-child.done:
			return nil, errors.New("VMM exited before API readiness")
		case <-deadline.C:
			return nil, errors.New("VMM API timeout")
		case <-time.After(20 * time.Millisecond):
		}
	}
	child.output.advance("vmm-configuration")
	r, e = b.readReceipt(m.ID)
	if e != nil {
		return nil, e
	}
	if e = verifyCgroup(m.ID, r, limits); e != nil {
		return nil, e
	}
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", apiPath)
	}}
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer tr.CloseIdleConnections()
	if e = b.configureVMM(ctx, client, m, network); e != nil {
		return nil, e
	}
	guest = protocol.NewGuestClient(filepath.Join(jail, "vsock.sock"), token, r.RotatingToken)
	child.output.advance("authenticated-guest-readiness")
	readyCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for {
		if guestReady(readyCtx, guest) == nil {
			break
		}
		select {
		case <-readyCtx.Done():
			return nil, errors.New("authenticated guest readiness failed")
		case <-child.done:
			return nil, errors.New("VMM died during guest boot")
		case <-time.After(100 * time.Millisecond):
		}
	}
	r.Ready = true
	if e = b.saveReceipt(m.ID, r); e != nil {
		return nil, e
	}
	b.setGuest(m.ID, guest)
	child.output.advance("ready")
	return guest, nil
}

func (b *Backend) stageArtifact(jail, filename, source string, mode os.FileMode) (string, error) {
	path := filepath.Join(jail, filename)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return path, copyFile(source, path, mode)
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("invalid staged %s file", filename)
	}
	return path, nil
}

func stageBootstrap(jail string, bootstrap protocol.Bootstrap, uid, gid int) error {
	block, err := bootstrap.Encode()
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(jail, ".bootstrap-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := file.Write(block); err != nil {
		return err
	}
	if err := file.Chmod(0400); err != nil {
		return err
	}
	if err := file.Chown(uid, gid); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(jail, "bootstrap.raw"))
}
func (b *Backend) Stop(ctx context.Context, id string) error {
	if !security.ID(id) {
		return errors.New("invalid machine ID")
	}
	release, err := b.operations.Lock(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	return b.stopLocked(ctx, id)
}

func (b *Backend) stopLocked(ctx context.Context, id string) (err error) {
	defer func() {
		if err != nil {
			slog.Warn("VMM cleanup failed", "machine", id, "error", err)
		}
	}()
	r, err := b.readReceipt(id)
	if errors.Is(err, os.ErrNotExist) {
		return b.checkLegacyJail(id)
	}
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := b.requestShutdown(ctx, id, r); err != nil {
		return err
	}
	if err := b.terminate(ctx, r); err != nil {
		return err
	}
	if err := errors.Join(b.network.Cleanup(ctx, id), removeCgroup(ctx, id, r)); err != nil {
		return err
	}
	b.setGuest(id, nil)
	jail := b.jailAt(id, r.JailBase)
	// Jailer creates this PID file exclusively, including without --new-pid-ns.
	// Remove it only after the receipt-verified process has exited. Its contents
	// are never an authority for process identity or signaling.
	for _, name := range []string{"api.sock", "vsock.sock", "bootstrap.raw", r.JailBase, r.JailBase + ".pid", "dev", "run", "sys", "old_root"} {
		if err := os.RemoveAll(filepath.Join(jail, name)); err != nil {
			return err
		}
	}
	if r.PID == 0 {
		return nil
	}
	return b.saveReceipt(id, receipt{UID: r.UID, GID: r.GID, JailBase: r.JailBase, ImageID: r.ImageID})
}

func (b *Backend) requestShutdown(ctx context.Context, id string, r receipt) error {
	if !r.Ready {
		return nil
	}
	fd, err := b.process(r)
	if err != nil || fd == nil {
		return err
	}
	fd.Close()
	guest := protocol.NewGuestClient(filepath.Join(b.jailAt(id, r.JailBase), "vsock.sock"), r.Token, r.RotatingToken)
	defer guest.HTTP.CloseIdleConnections()
	request, cancel := context.WithTimeout(ctx, 2*time.Second)
	resp, err := guest.Do(request, "POST", "/shutdown", nil)
	if err != nil {
		cancel()
		return nil
	}
	resp.Body.Close()
	cancel()
	if resp.StatusCode != http.StatusAccepted {
		return nil
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	grace := time.NewTimer(4 * time.Second)
	defer grace.Stop()
	for {
		start, err := procStart(r.PID)
		if err != nil || start != r.Start {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-grace.C:
			return nil
		case <-ticker.C:
		}
	}
}

// Recover reattaches the client only after the original process and its
// authenticated guest endpoint have both been identified.
func (b *Backend) Recover(ctx context.Context, id string) (bool, error) {
	if !security.ID(id) {
		return false, errors.New("invalid machine ID")
	}
	release, err := b.operations.Lock(ctx, id)
	if err != nil {
		return false, err
	}
	defer release()
	r, err := b.readReceipt(id)
	if errors.Is(err, os.ErrNotExist) {
		return false, b.checkLegacyJail(id)
	}
	if err != nil || !r.Ready {
		return false, err
	}
	fd, err := b.process(r)
	if err != nil || fd == nil {
		return false, err
	}
	defer fd.Close()
	guest := b.Guest(id)
	if guest == nil {
		guest = protocol.NewGuestClient(filepath.Join(b.jailAt(id, r.JailBase), "vsock.sock"), r.Token, r.RotatingToken)
	}
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := guestReady(probe, guest); err != nil {
		guest.HTTP.CloseIdleConnections()
		return false, fmt.Errorf("recover authenticated guest: %w", err)
	}
	if b.Guest(id) != guest {
		b.setGuest(id, guest)
	}
	return true, nil
}

func guestReady(ctx context.Context, guest *protocol.Client) error {
	resp, err := guest.Do(ctx, "GET", "/health", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("guest health returned %d", resp.StatusCode)
	}
	var health struct {
		Status   string `json:"status"`
		Protocol string `json:"protocol"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&health); err != nil ||
		health.Status != "ready" || health.Protocol != protocol.Version {
		return errors.New("guest health did not identify a ready protocol endpoint")
	}
	return nil
}

func (b *Backend) Guest(id string) *protocol.Client {
	b.guestsMu.RLock()
	defer b.guestsMu.RUnlock()
	return b.guests[id]
}

func (b *Backend) setGuest(id string, client *protocol.Client) {
	b.guestsMu.Lock()
	defer b.guestsMu.Unlock()
	if previous := b.guests[id]; previous != nil {
		previous.HTTP.CloseIdleConnections()
	}
	if client == nil {
		delete(b.guests, id)
	} else {
		b.guests[id] = client
	}
}
func (b *Backend) Destroy(ctx context.Context, id string) error {
	if !security.ID(id) {
		return errors.New("invalid ID")
	}
	release, err := b.operations.Lock(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	if err := b.stopLocked(ctx, id); err != nil {
		return err
	}
	r, err := b.readReceipt(id)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	jailBase := r.JailBase
	if jailBase == "" {
		jailBase = b.binary()
	}
	if err := os.RemoveAll(filepath.Dir(b.jailAt(id, jailBase))); err != nil {
		return err
	}
	if err := os.Remove(b.receiptPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return storage.SyncDirectory(b.stateDir)
}

func (b *Backend) checkLegacyJail(id string) error {
	for _, name := range []string{"api.sock", "vsock.sock"} {
		_, err := os.Lstat(filepath.Join(b.jail(id), name))
		if err == nil {
			return errors.New("unjournaled jail sockets require operator reconciliation")
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (b *Backend) jail(id string) string {
	return b.jailAt(id, b.binary())
}

func (b *Backend) jailAt(id, binary string) string {
	return filepath.Join(b.cfg.Root, binary, id, "root")
}

func (b *Backend) binary() string {
	return filepath.Base(b.manifest.Artifacts["firecracker"].Path)
}

func (b *Backend) Disk(id string) string {
	if security.ID(id) {
		if r, err := b.readReceipt(id); err == nil {
			return filepath.Join(b.jailAt(id, r.JailBase), "rootfs.ext4")
		}
	}
	return filepath.Join(b.jail(id), "rootfs.ext4")
}

func validateSocketPaths(root, binary, id string) error {
	if !security.UnixSocketPath(filepath.Join(root, binary, id, "root", "vsock.sock")) {
		return errors.New("backend.root is too long for jailed API/vsock Unix socket paths; use a shorter protected directory")
	}
	return nil
}
