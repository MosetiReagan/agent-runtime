package execution

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestResizeExt4UsesMountedFilesystemDescriptor(t *testing.T) {
	const mountFD, deviceFD, blockSize = 3, 4, 4096
	var calls int
	err := resizeExt4(mountFD, deviceFD, blockSize, func(fd, request uintptr, value *uint64) error {
		calls++
		switch calls {
		case 1:
			if fd != deviceFD || request != blockDeviceSize {
				t.Fatalf("expected capacity ioctl on the block device, got fd=%d request=%#x", fd, request)
			}
			*value = 3 << 30
		case 2:
			if fd != mountFD || request != ext4ResizeFS || *value != (3<<30)/blockSize {
				t.Fatalf("expected resize ioctl on the mount, got fd=%d request=%#x blocks=%d", fd, request, *value)
			}
		default:
			t.Fatalf("unexpected ioctl #%d", calls)
		}
		return nil
	})
	if err != nil || calls != 2 {
		t.Fatalf("resize returned %v after %d ioctls", err, calls)
	}
}

func TestResizeExt4PropagatesKernelError(t *testing.T) {
	err := resizeExt4(3, 4, 4096, func(_, request uintptr, value *uint64) error {
		if request == blockDeviceSize {
			*value = 2 << 30
			return nil
		}
		return syscall.EBUSY
	})
	if !errors.Is(err, syscall.EBUSY) {
		t.Fatalf("resize error = %v", err)
	}
}

func TestResizeMountedExt4RejectsRegularFile(t *testing.T) {
	root := t.TempDir()
	disk := filepath.Join(root, "disk")
	if err := os.WriteFile(disk, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := resizeMountedExt4(root, disk); err == nil {
		t.Fatal("accepted a regular file as the mounted block device")
	}
}
