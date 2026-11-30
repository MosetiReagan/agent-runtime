//go:build linux

package firecracker

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/internal/storage"
)

const (
	identityCount = 1 << 16
	// Linux amd64 syscall numbers. The backend only supports linux/amd64.
	pidfdOpen       = 434
	pidfdSendSignal = 424
)

type receipt struct {
	UID           int    `json:"uid"`
	GID           int    `json:"gid"`
	JailBase      string `json:"jail_base,omitempty"`
	CgroupParent  string `json:"cgroup_parent,omitempty"`
	PID           int    `json:"pid,omitempty"`
	Boot          string `json:"boot,omitempty"`
	Start         uint64 `json:"start,omitempty"`
	Token         string `json:"token,omitempty"`
	Ready         bool   `json:"ready,omitempty"`
	ImageID       string `json:"image_id,omitempty"`
	RotatingToken bool   `json:"rotating_token,omitempty"`
	LiveResize    bool   `json:"live_resize,omitempty"`
}

func trustedDirectory(path string) error {
	for current := path; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != 0 {
			return fmt.Errorf("directory %s must be root-owned and protected against changes", current)
		}
		if filepath.Dir(current) == current {
			return nil
		}
	}
}

func openSupervisor(root string) (*os.File, string, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, "", err
	}
	if err := trustedDirectory(root); err != nil {
		return nil, "", err
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return nil, "", err
	}
	fd, err := syscall.Open(filepath.Join(root, "lock"), syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, "", err
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		syscall.Close(fd)
		return nil, "", fmt.Errorf("jail root already in use: %w", err)
	}
	// Fail at startup on hosts without pidfds, before a jail can be launched.
	if probe, err := openPID(os.Getpid()); err != nil {
		syscall.Close(fd)
		return nil, "", fmt.Errorf("pidfd support required: %w", err)
	} else {
		probe.Close()
	}
	return os.NewFile(uintptr(fd), "jail supervisor lock"), strings.TrimSpace(string(boot)), nil
}

func (b *Backend) receiptPath(id string) string { return filepath.Join(b.stateDir, id+".json") }

func (b *Backend) readReceipt(id string) (receipt, error) {
	var r receipt
	data, err := os.ReadFile(b.receiptPath(id))
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, err
	}
	if r.JailBase == "" {
		r.JailBase = b.binary()
	}
	if r.UID < 1 || r.GID < 1 || r.PID < 0 ||
		(r.PID > 0 && (r.Boot == "" || r.Start == 0)) || (r.Ready && !r.hasToken()) ||
		(r.ImageID != "" && (len(r.ImageID) != 64 || !security.ID(r.ImageID))) || !validBinary(r.JailBase) || (r.CgroupParent != "" && !validCgroupParent(r.CgroupParent)) {
		return receipt{}, errors.New("invalid machine process receipt")
	}
	return r, nil
}

func (r receipt) hasToken() bool {
	decoded, err := hex.DecodeString(r.Token)
	return r.PID > 0 && err == nil && len(decoded) == 32
}

func (b *Backend) saveReceipt(id string, r receipt) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return storage.WritePrivateFile(b.receiptPath(id), data)
}

func (b *Backend) reserveIdentity(id string) (receipt, error) {
	b.identityMu.Lock()
	defer b.identityMu.Unlock()
	entries, err := os.ReadDir(b.stateDir)
	if err != nil {
		return receipt{}, err
	}
	uids, gids := map[int]bool{}, map[int]bool{}
	for _, entry := range entries {
		owner, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		if !security.ID(owner) || !entry.Type().IsRegular() {
			return receipt{}, errors.New("invalid identity reservation entry")
		}
		r, err := b.readReceipt(owner)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return receipt{}, err
		}
		uids[r.UID], gids[r.GID] = true, true
	}
	digest := sha256.Sum256([]byte(id))
	base := int(binary.BigEndian.Uint16(digest[:2]))
	for i := 0; i < identityCount; i++ {
		offset := (base + i) % identityCount
		uid, gid := b.cfg.UID+offset, b.cfg.GID+offset
		if !uids[uid] && !gids[gid] {
			r := receipt{UID: uid, GID: gid, JailBase: b.binary()}
			return r, b.saveReceipt(id, r)
		}
	}
	return receipt{}, errors.New("VMM identity pool exhausted")
}

func procStart(pid int) (uint64, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	line := string(data)
	closeName := strings.LastIndex(line, ") ")
	if closeName < 0 {
		return 0, errors.New("invalid process identity")
	}
	fields := strings.Fields(line[closeName+2:])
	if len(fields) <= 19 {
		return 0, errors.New("incomplete process identity")
	}
	if fields[0] == "Z" || fields[0] == "X" {
		return 0, nil
	}
	return strconv.ParseUint(fields[19], 10, 64)
}

func openPID(pid int) (*os.File, error) {
	fd, _, errno := syscall.Syscall(pidfdOpen, uintptr(pid), 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return os.NewFile(fd, "vmm-pidfd"), nil
}

func (b *Backend) process(r receipt) (*os.File, error) {
	if r.PID == 0 || r.Boot != b.bootID {
		return nil, nil
	}
	fd, err := openPID(r.PID)
	if errors.Is(err, syscall.ESRCH) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	start, err := procStart(r.PID)
	if err != nil || start != r.Start {
		fd.Close()
		return nil, err
	}
	return fd, nil
}

func signalProcess(fd *os.File, sig syscall.Signal) error {
	_, _, errno := syscall.Syscall6(pidfdSendSignal, fd.Fd(), uintptr(sig), 0, 0, 0, 0)
	if errno != 0 && errno != syscall.ESRCH {
		return errno
	}
	return nil
}

func (b *Backend) terminate(ctx context.Context, r receipt) error {
	fd, err := b.process(r)
	if err != nil || fd == nil {
		return err
	}
	defer fd.Close()
	if err := signalProcess(fd, syscall.SIGTERM); err != nil {
		return err
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	escalate := time.NewTimer(3 * time.Second)
	defer escalate.Stop()
	for {
		start, err := procStart(r.PID)
		if err != nil || start != r.Start {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-escalate.C:
			if err := signalProcess(fd, syscall.SIGKILL); err != nil {
				return err
			}
		case <-ticker.C:
		}
	}
}

// The child cannot exec Jailer until its identity is durable. A host-agent
// crash before publication closes the pipe and leaves no untracked VMM.
func (b *Backend) launch(id string, r receipt, token string, args []string) (*launchedVMM, error) {
	reader, gate, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer gate.Close()
	defer reader.Close()
	const waitForReceipt = "IFS= read -r start && [ \"$start\" = start ] || exit 125\nexec \"$@\""
	shellArgs := append([]string{"-c", waitForReceipt, "jailer-gate", b.manifest.Artifacts["jailer"].Path}, args...)
	cmd := exec.Command("/bin/sh", shellArgs...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C"}
	output := &startupOutput{stage: "receipt-gate", token: token}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = reader, output, output
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		err := cmd.Wait()
		output.log(id, "child-exit", err, cmd.ProcessState)
		close(done)
	}()
	start, err := procStart(cmd.Process.Pid)
	if err != nil {
		return nil, err
	}
	if start == 0 {
		return nil, errors.New("Jailer gate exited before publication")
	}
	r.PID, r.Boot, r.Start, r.Token = cmd.Process.Pid, b.bootID, start, token
	if err := b.saveReceipt(id, r); err != nil {
		return nil, err
	}
	output.advance("api-readiness")
	if _, err := io.WriteString(gate, "start\n"); err != nil {
		return nil, err
	}
	return &launchedVMM{done: done, output: output}, nil
}
