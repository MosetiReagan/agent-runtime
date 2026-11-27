//go:build linux

package security

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func readKey(path string, limit int, private bool) ([]byte, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("key path must be clean and absolute")
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "key file")
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > int64(limit) {
		return nil, errors.New("invalid key file size or type")
	}
	mode := os.FileMode(0022)
	if private {
		mode = 0077
	}
	owner := int(info.Sys().(*syscall.Stat_t).Uid)
	if (owner != 0 && owner != os.Geteuid()) || info.Mode().Perm()&mode != 0 {
		return nil, errors.New("key file is not protected")
	}
	data := make([]byte, int(info.Size()))
	if _, err := io.ReadFull(file, data); err != nil {
		return nil, err
	}
	return data, nil
}
