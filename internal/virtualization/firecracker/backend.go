// Package firecracker launches only jailed microVMs. No container/unjailed fallback.
package firecracker

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"example.org/agent-runtime/internal/artifacts"
	"example.org/agent-runtime/internal/security"
	"example.org/agent-runtime/pkg/api"
	"example.org/agent-runtime/pkg/protocol"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Config struct {
	Root         string `json:"root"`
	Manifest     string `json:"manifest"`
	UID          int    `json:"uid"`
	GID          int    `json:"gid"`
	CgroupParent string `json:"cgroup_parent"`
}
type instance struct {
	cmd   *exec.Cmd
	guest *protocol.Client
	done  chan struct{}
	jail  string
}
type Backend struct {
	cfg       Config
	manifest  artifacts.Manifest
	mu        sync.Mutex
	instances map[string]*instance
}

func New(c Config) (*Backend, error) {
	if !filepath.IsAbs(c.Root) || c.UID < 1 || c.GID < 1 || c.CgroupParent == "" || filepath.IsAbs(c.CgroupParent) || strings.Contains(c.CgroupParent, "..") {
		return nil, errors.New("invalid isolated backend config")
	}
	m, e := artifacts.Read(c.Manifest)
	if e != nil {
		return nil, e
	}
	v := artifacts.Verify(m)
	if v.Status != "VERIFIED" {
		return nil, errors.New("artifact integrity verification failed")
	}
	if os.Geteuid() != 0 {
		return nil, errors.New("Jailer provisioning requires authorized root context")
	}
	return &Backend{cfg: c, manifest: m, instances: map[string]*instance{}}, nil
}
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
	return os.Link(d.Name(), dst)
}
func (b *Backend) Start(ctx context.Context, m api.Machine) (*protocol.Client, error) {
	if !security.ID(m.ID) {
		return nil, errors.New("invalid machine ID")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if i := b.instances[m.ID]; i != nil {
		select {
		case <-i.done:
			delete(b.instances, m.ID)
		default:
			return nil, errors.New("VMM already active")
		}
	}
	digest := sha256.Sum256([]byte(m.ID))
	identityOffset := int(binary.BigEndian.Uint16(digest[:2]))
	uid := b.cfg.UID + identityOffset
	gid := b.cfg.GID + identityOffset
	for otherID := range b.instances {
		otherDigest := sha256.Sum256([]byte(otherID))
		if otherID != m.ID && binary.BigEndian.Uint16(otherDigest[:2]) == binary.BigEndian.Uint16(digest[:2]) {
			return nil, errors.New("VMM identity allocation collision")
		}
	}
	fc := b.manifest.Artifacts["firecracker"].Path
	jail := filepath.Join(b.cfg.Root, filepath.Base(fc), m.ID, "root")
	if e := os.MkdirAll(jail, 0700); e != nil {
		return nil, e
	}
	if e := os.Chown(jail, uid, gid); e != nil {
		return nil, e
	}
	kernel := filepath.Join(jail, "kernel")
	if _, e := os.Stat(kernel); os.IsNotExist(e) {
		if e = copyFile(b.manifest.Artifacts["kernel"].Path, kernel, 0400); e != nil {
			return nil, e
		}
	}
	disk := filepath.Join(jail, "rootfs.ext4")
	if _, e := os.Stat(disk); os.IsNotExist(e) {
		if e = copyFile(b.manifest.Artifacts["rootfs"].Path, disk, 0600); e != nil {
			return nil, e
		}
	}
	info, e := os.Stat(disk)
	if e != nil {
		return nil, e
	}
	if info.Size() > int64(m.Resources.DiskGB)<<30 {
		return nil, errors.New("base image exceeds requested disk quota")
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
	bootstrap := protocol.Bootstrap{Version: protocol.Version, Token: token}
	if e = stageBootstrap(jail, bootstrap, uid, gid); e != nil {
		return nil, e
	}
	defer os.Remove(filepath.Join(jail, "bootstrap.raw"))
	for _, name := range []string{"api.sock", "vsock.sock"} {
		if e = os.Remove(filepath.Join(jail, name)); e != nil && !errors.Is(e, os.ErrNotExist) {
			return nil, e
		}
	}
	args := []string{"--id", m.ID, "--exec-file", fc, "--uid", strconv.Itoa(uid), "--gid", strconv.Itoa(gid), "--chroot-base-dir", b.cfg.Root, "--cgroup-version", "2", "--parent-cgroup", b.cfg.CgroupParent, "--cgroup", fmt.Sprintf("cpu.max=%d 100000", m.Resources.CPU*100000), "--cgroup", fmt.Sprintf("memory.max=%d", (int64(m.Resources.MemoryMB)+128)<<20), "--cgroup", "pids.max=128", "--resource-limit", "no-file=256", "--resource-limit", "fsize=1099511627776", "--", "--api-sock", "/api.sock"}
	cmd := exec.Command(b.manifest.Artifacts["jailer"].Path, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	i := &instance{cmd: cmd, done: make(chan struct{}), jail: jail}
	b.instances[m.ID] = i
	go func() { cmd.Wait(); close(i.done) }()
	ok := false
	defer func() {
		if !ok {
			syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-i.done
			delete(b.instances, m.ID)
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
		case <-i.done:
			return nil, errors.New("VMM exited before API readiness")
		case <-deadline.C:
			return nil, errors.New("VMM API timeout")
		case <-time.After(20 * time.Millisecond):
		}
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
		{"/actions", map[string]string{"action_type": "InstanceStart"}},
	} {
		if e = put(item.path, item.body); e != nil {
			return nil, e
		}
	}
	guest := protocol.NewClient(filepath.Join(jail, "vsock.sock"), token)
	readyCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	for {
		resp, e := guest.Do(readyCtx, "GET", "/health", nil)
		if e == nil {
			io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			if resp.StatusCode == 200 {
				break
			}
		}
		select {
		case <-readyCtx.Done():
			return nil, errors.New("authenticated guest readiness failed")
		case <-i.done:
			return nil, errors.New("VMM died during guest boot")
		case <-time.After(100 * time.Millisecond):
		}
	}
	i.guest = guest
	ok = true
	return guest, nil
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
	b.mu.Lock()
	i := b.instances[id]
	b.mu.Unlock()
	if i == nil {
		return nil
	}
	select {
	case <-i.done:
		return nil
	default:
	}
	if e := syscall.Kill(-i.cmd.Process.Pid, syscall.SIGTERM); e != nil && e != syscall.ESRCH {
		return e
	}
	select {
	case <-i.done:
		return nil
	case <-ctx.Done():
		syscall.Kill(-i.cmd.Process.Pid, syscall.SIGKILL)
		return ctx.Err()
	case <-time.After(5 * time.Second):
		syscall.Kill(-i.cmd.Process.Pid, syscall.SIGKILL)
		<-i.done
		return nil
	}
}
func (b *Backend) Alive(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	i := b.instances[id]
	if i == nil {
		return false
	}
	select {
	case <-i.done:
		return false
	default:
		return true
	}
}
func (b *Backend) Guest(id string) *protocol.Client {
	b.mu.Lock()
	defer b.mu.Unlock()
	if i := b.instances[id]; i != nil {
		return i.guest
	}
	return nil
}
func (b *Backend) Destroy(ctx context.Context, id string) error {
	if !security.ID(id) {
		return errors.New("invalid ID")
	}
	if e := b.Stop(ctx, id); e != nil {
		return e
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.instances, id)
	path := filepath.Join(b.cfg.Root, filepath.Base(b.manifest.Artifacts["firecracker"].Path), id)
	return os.RemoveAll(path)
}
func (b *Backend) Disk(id string) string {
	return filepath.Join(b.cfg.Root, filepath.Base(b.manifest.Artifacts["firecracker"].Path), id, "root", "rootfs.ext4")
}
