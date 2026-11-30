//go:build linux

package firecracker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func validCgroupParent(path string) bool {
	return path != "" && path != "." && !filepath.IsAbs(path) && filepath.Clean(path) == path &&
		!strings.HasPrefix(path, "../") && path != ".." && !strings.ContainsAny(path, "\r\n\x00")
}

func cgroupPath(parent, id string) string { return filepath.Join("/sys/fs/cgroup", parent, id) }

func verifyCgroup(id string, r receipt, limits map[string]string) error {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", r.PID))
	if err != nil {
		return err
	}
	expected := "0::/" + r.CgroupParent + "/" + id
	if !strings.Contains("\n"+string(data)+"\n", "\n"+expected+"\n") {
		return errors.New("Jailer process is outside its configured cgroup")
	}
	for name, value := range limits {
		data, err := os.ReadFile(filepath.Join(cgroupPath(r.CgroupParent, id), name))
		if err != nil || strings.TrimSpace(string(data)) != value {
			return fmt.Errorf("Jailer did not apply %s", name)
		}
	}
	return nil
}

func removeCgroup(ctx context.Context, id string, r receipt) error {
	if r.CgroupParent == "" {
		return nil
	}
	group := cgroupPath(r.CgroupParent, id)
	if _, err := os.Stat(group); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	// The leader can disappear from /proc before its final threads leave the
	// cgroup. Wait for the kernel's population gate; never signal extra tasks
	// or release the allocation while the owned cgroup is still populated.
	drain, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := waitCgroupEmpty(drain, group); err != nil {
		return err
	}
	if err := syscall.Rmdir(group); err != nil && !errors.Is(err, syscall.ENOENT) {
		return err
	}
	return nil
}

func waitCgroupEmpty(ctx context.Context, group string) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		data, err := os.ReadFile(filepath.Join(group, "cgroup.events"))
		if err != nil {
			return err
		}
		if strings.Contains("\n"+string(data)+"\n", "\npopulated 0\n") {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("managed cgroup still has processes: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
