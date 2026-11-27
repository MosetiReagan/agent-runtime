//go:build linux

package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const (
	cloneFile = 0x40049409 // Linux FICLONE
	seekData  = 3          // Linux SEEK_DATA
	diskBlock = 1 << 20
)

func openDisk(path string) (*os.File, os.FileInfo, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, errors.New("regular disk required")
	}
	return f, info, nil
}

type diskReader struct {
	file     *os.File
	canSeek  bool
	nextData int64
	zero     []byte
}

func newDiskReader(file *os.File) *diskReader {
	return &diskReader{file: file, canSeek: true, nextData: -1, zero: make([]byte, diskBlock)}
}

// read returns true if a block consists entirely of zeros. ReadAt keeps
// offsets independent of the SEEK_DATA optimization.
func (r *diskReader) read(offset int64, block []byte) (bool, error) {
	if r.canSeek && r.nextData < offset {
		start, err := r.file.Seek(offset, seekData)
		switch {
		case err == nil:
			r.nextData = start
		case errors.Is(err, syscall.ENXIO):
			r.nextData = 1 << 62
		case errors.Is(err, syscall.EINVAL), errors.Is(err, syscall.EOPNOTSUPP):
			r.canSeek = false
		default:
			return false, err
		}
	}
	if r.canSeek && r.nextData >= offset+int64(len(block)) {
		return true, nil
	}
	if _, err := r.file.ReadAt(block, offset); err != nil {
		return false, err
	}
	return bytes.Equal(block, r.zero[:len(block)]), nil
}

// CloneDisk atomically stages a base image by reflink or by sparse copying.
// The destination must be new and located in a protected machine directory.
func CloneDisk(ctx context.Context, src, dest string, limit int64, reserve bool) error {
	base, info, err := openDisk(src)
	if err != nil {
		return err
	}
	defer base.Close()
	if info.Size() < 1 || info.Size() > limit {
		return errors.New("base image exceeds the requested disk size or is empty")
	}
	out, err := os.CreateTemp(filepath.Dir(dest), ".stage-disk-*")
	if err != nil {
		return err
	}
	defer out.Close()
	defer os.Remove(out.Name())
	cloned := false
	if !reserve {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, out.Fd(), cloneFile, base.Fd())
		cloned = errno == 0
	}
	if !cloned {
		if err := out.Truncate(0); err != nil {
			return err
		}
		if err := copySparse(ctx, out, base, info.Size()); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if reserve {
		if err := syscall.Fallocate(int(out.Fd()), 0, 0, limit); err != nil {
			return err
		}
	}
	if err := out.Truncate(limit); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Link(out.Name(), dest); err != nil {
		return err
	}
	return SyncDirectory(filepath.Dir(dest))
}

func copySparse(ctx context.Context, output, source *os.File, size int64) error {
	in := newDiskReader(source)
	buf := make([]byte, diskBlock)
	for offset := int64(0); offset < size; offset += int64(len(buf)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		block := buf[:min(int64(len(buf)), size-offset)]
		hole, err := in.read(offset, block)
		if err != nil {
			return err
		}
		if !hole {
			if _, err := output.WriteAt(block, offset); err != nil {
				return err
			}
		}
	}
	return output.Truncate(size)
}

// SizeDisk expands an existing regular disk without interpreting guest filesystem
// bytes on the host. Older, smaller disks are promoted on their next start.
func SizeDisk(path string, limit int64, reserve bool) error {
	fd, err := syscall.Open(path, syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("regular disk required")
	}
	size := info.Size()
	if size < 1 || size > limit {
		return fmt.Errorf("disk size %d exceeds the machine allocation or is empty", size)
	}
	if reserve {
		// New reserved disks never share reflink extents. Reserve all holes
		// before the VMM can write them, including newly expanded capacity.
		if err := syscall.Fallocate(fd, 0, 0, limit); err != nil {
			return err
		}
	} else if size == limit {
		return nil
	}
	if err := file.Truncate(limit); err != nil {
		return err
	}
	return file.Sync()
}

func replaceDisk(ctx context.Context, path string, write func(*os.File) error) error {
	previous, info, err := openDisk(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	uid, gid := 0, 0
	if previous != nil {
		previous.Close()
		st := info.Sys().(*syscall.Stat_t)
		uid, gid = int(st.Uid), int(st.Gid)
	}
	out, err := os.CreateTemp(filepath.Dir(path), ".restore-*")
	if err != nil {
		return err
	}
	defer out.Close()
	defer os.Remove(out.Name())
	if err := write(out); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := out.Chown(uid, gid); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Rename(out.Name(), path); err != nil {
		return err
	}
	return SyncDirectory(filepath.Dir(path))
}

func writeFull(w io.Writer, b []byte) error {
	n, err := w.Write(b)
	if err == nil && n != len(b) {
		return io.ErrShortWrite
	}
	return err
}
