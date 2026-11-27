// Package firecracker launches only jailed microVMs. No container/unjailed fallback.
package firecracker

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"example.org/agent-runtime/internal/artifacts"
	"example.org/agent-runtime/internal/networking"
	"example.org/agent-runtime/internal/security"
	"example.org/agent-runtime/internal/storage"
	"example.org/agent-runtime/internal/syncutil"
	"example.org/agent-runtime/pkg/api"
	"example.org/agent-runtime/pkg/protocol"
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
	if !filepath.IsAbs(c.Root) || filepath.Clean(c.Root) != c.Root || c.UID < 1 || c.GID < 1 ||
		int64(c.UID) > maxIdentityBase || int64(c.GID) > maxIdentityBase || !validCgroupParent(c.CgroupParent) {
		return nil, errors.New("invalid isolated backend config")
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
	fc := b.manifest.Artifacts["firecracker"].Path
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
	cpuMax := fmt.Sprintf("%d 100000", m.Resources.CPU*100000)
	memoryMax := strconv.FormatInt((int64(m.Resources.MemoryMB)+128)<<20, 10)
	const pidsMax = "128"
	args := []string{
		"--id", m.ID, "--exec-file", fc, "--uid", strconv.Itoa(uid), "--gid", strconv.Itoa(gid),
		"--chroot-base-dir", b.cfg.Root, "--cgroup-version", "2", "--parent-cgroup", b.cfg.CgroupParent,
		"--cgroup", "cpu.max=" + cpuMax, "--cgroup", "memory.max=" + memoryMax,
		"--cgroup", "pids.max=" + pidsMax, "--resource-limit", "no-file=256",
		"--resource-limit", "fsize=1099511627776",
	}
	if network != nil {
		args = append(args, "--netns", network.NamespacePath())
	}
	args = append(args, "--", "--api-sock", "/api.sock")
	done, e := b.launch(m.ID, r, token, args)
	if e != nil {
		return nil, e
	}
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
		case <-done:
			return nil, errors.New("VMM exited before API readiness")
		case <-deadline.C:
			return nil, errors.New("VMM API timeout")
		case <-time.After(20 * time.Millisecond):
		}
	}
	r, e = b.readReceipt(m.ID)
	if e != nil {
		return nil, e
	}
	if e = verifyCgroup(m.ID, r, map[string]string{"cpu.max": cpuMax, "memory.max": memoryMax, "pids.max": pidsMax}); e != nil {
		return nil, e
	}
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", apiPath)
	}}
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
	defer tr.CloseIdleConnections()
	put := func(path string, value any) error {
		data, _ := json.Marshal(value)
		req, e := http.NewRequestWithContext(ctx, "PUT", "http://vmm"+path, bytes.NewReader(data))
		if e != nil {
			return e
		}
		resp, e := client.Do(req)
		if e != nil {
			return e
		}
		defer resp.Body.Close()
		if resp.StatusCode != 204 {
			return fmt.Errorf("VMM configuration %s rejected: %d", path, resp.StatusCode)
		}
		return nil
	}
	for _, item := range []struct {
		path string
		body any
	}{
		{"/machine-config", map[string]any{"vcpu_count": m.Resources.CPU, "mem_size_mib": m.Resources.MemoryMB}},
		{"/boot-source", map[string]string{"kernel_image_path": "/kernel", "boot_args": "console=ttyS0 reboot=k panic=1 pci=off root=/dev/vda rw init=/sbin/init " + protocol.BootstrapArgument}},
		{"/drives/rootfs", map[string]any{"drive_id": "rootfs", "path_on_host": "/rootfs.ext4", "is_root_device": true, "is_read_only": false}},
		{"/drives/bootstrap", map[string]any{"drive_id": "bootstrap", "path_on_host": "/bootstrap.raw", "is_root_device": false, "is_read_only": true}},
		{"/vsock", map[string]any{"guest_cid": 3, "uds_path": "/vsock.sock"}},
	} {
		if e = put(item.path, item.body); e != nil {
			return nil, e
		}
	}
	if network != nil {
		interfaceConfig := map[string]any{
			"iface_id": "eth0", "host_dev_name": network.Plan.Tap, "guest_mac": network.Plan.GuestMAC,
		}
		for field, limit := range map[string]int{
			"rx_rate_limiter": b.cfg.Network.IngressKiB, "tx_rate_limiter": b.cfg.Network.EgressKiB,
		} {
			if limit > 0 {
				interfaceConfig[field] = map[string]any{"bandwidth": map[string]int{"size": limit * 1024, "refill_time": 1000}}
			}
		}
		err := put("/network-interfaces/eth0", interfaceConfig)
		if err != nil {
			return nil, err
		}
	}
	if e = put("/actions", map[string]string{"action_type": "InstanceStart"}); e != nil {
		return nil, e
	}
	guest = protocol.NewGuestClient(filepath.Join(jail, "vsock.sock"), token, r.RotatingToken)
	readyCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for {
		if guestReady(readyCtx, guest) == nil {
			break
		}
		select {
		case <-readyCtx.Done():
			return nil, errors.New("authenticated guest readiness failed")
		case <-done:
			return nil, errors.New("VMM died during guest boot")
		case <-time.After(100 * time.Millisecond):
		}
	}
	r.Ready = true
	if e = b.saveReceipt(m.ID, r); e != nil {
		return nil, e
	}
	b.setGuest(m.ID, guest)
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

func (b *Backend) stopLocked(ctx context.Context, id string) error {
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
	if err := errors.Join(b.network.Cleanup(ctx, id), removeCgroup(id, r)); err != nil {
		return err
	}
	b.setGuest(id, nil)
	jail := b.jailAt(id, r.JailBase)
	for _, name := range []string{"api.sock", "vsock.sock", "bootstrap.raw", r.JailBase, "dev", "run", "sys", "old_root"} {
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
	if b.Guest(id) != nil {
		return true, nil
	}
	guest := protocol.NewGuestClient(filepath.Join(b.jailAt(id, r.JailBase), "vsock.sock"), r.Token, r.RotatingToken)
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := guestReady(probe, guest); err != nil {
		guest.HTTP.CloseIdleConnections()
		return false, fmt.Errorf("recover authenticated guest: %w", err)
	}
	b.setGuest(id, guest)
	return true, nil
}

func guestReady(ctx context.Context, guest *protocol.Client) error {
	resp, err := guest.Do(ctx, "GET", "/health", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("guest health returned %d", resp.StatusCode)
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
