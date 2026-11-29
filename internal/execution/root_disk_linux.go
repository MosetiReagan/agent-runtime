package execution

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

const GrowRootFlag = "grow-root-filesystem"

const (
	// Linux amd64 ioctl numbers from linux/fs.h and fs/ext4/ext4.h.
	blockDeviceSize = 0x80081272 // BLKGETSIZE64
	ext4ResizeFS    = 0x40086610 // EXT4_IOC_RESIZE_FS
	ext4Magic       = 0xef53
)

// GrowRootFilesystem runs the guest agent's resize mode under the caller's deadline.
func GrowRootFilesystem(ctx context.Context) error {
	output, err := exec.CommandContext(ctx, "/proc/self/exe", "--"+GrowRootFlag).CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("online ext4 resize: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// ResizeMountedRoot grows the guest's ext4 filesystem to its root drive's capacity.
func ResizeMountedRoot() error {
	return resizeMountedExt4("/", "/dev/vda")
}

func resizeMountedExt4(mountPath, devicePath string) error {
	mount, err := os.Open(mountPath)
	if err != nil {
		return err
	}
	defer mount.Close()
	// Kernels can prohibit raw writes to mounted devices. Read capacity on
	// the block device and send the resize ioctl to the mounted filesystem.
	device, err := os.Open(devicePath)
	if err != nil {
		return err
	}
	defer device.Close()

	var root, disk syscall.Stat_t
	if err := syscall.Fstat(int(mount.Fd()), &root); err != nil {
		return err
	}
	if err := syscall.Fstat(int(device.Fd()), &disk); err != nil {
		return err
	}
	if root.Mode&syscall.S_IFMT != syscall.S_IFDIR || disk.Mode&syscall.S_IFMT != syscall.S_IFBLK || root.Dev != disk.Rdev {
		return fmt.Errorf("%s is not mounted from block device %s", mountPath, devicePath)
	}
	var fs syscall.Statfs_t
	if err := syscall.Fstatfs(int(mount.Fd()), &fs); err != nil {
		return err
	}
	if fs.Type != ext4Magic || fs.Bsize <= 0 {
		return fmt.Errorf("%s must be a mounted ext4 filesystem", mountPath)
	}
	return resizeExt4(mount.Fd(), device.Fd(), uint64(fs.Bsize), diskIoctl)
}

func diskIoctl(fd, request uintptr, value *uint64) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(unsafe.Pointer(value)))
	if errno != 0 {
		return errno
	}
	return nil
}

func resizeExt4(mountFD, deviceFD uintptr, blockSize uint64, ioctl func(uintptr, uintptr, *uint64) error) error {
	var capacity uint64
	if err := ioctl(deviceFD, blockDeviceSize, &capacity); err != nil {
		return fmt.Errorf("read root block device capacity: %w", err)
	}
	blocks := capacity / blockSize
	if blocks == 0 {
		return fmt.Errorf("root block device capacity %d is smaller than a filesystem block", capacity)
	}
	if err := ioctl(mountFD, ext4ResizeFS, &blocks); err != nil {
		return fmt.Errorf("grow mounted ext4 to %d blocks: %w", blocks, err)
	}
	return nil
}
