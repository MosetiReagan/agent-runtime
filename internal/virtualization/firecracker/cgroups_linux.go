//go:build linux

package firecracker

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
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

func removeCgroup(id string, r receipt) error {
	if r.CgroupParent == "" {
		return nil
	}
	group := cgroupPath(r.CgroupParent, id)
	if _, err := os.Stat(group); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(group, "cgroup.events"))
	if err != nil {
		return err
	}
	if !strings.Contains("\n"+string(data)+"\n", "\npopulated 0\n") {
		return errors.New("managed cgroup still has processes")
	}
	if err := syscall.Rmdir(group); err != nil && !errors.Is(err, syscall.ENOENT) {
		return err
	}
	return nil
}
