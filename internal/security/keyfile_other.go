//go:build !linux

package security

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

func readKey(path string, limit int, private bool) ([]byte, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("key path must be clean and absolute")
	}
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() {
		return nil, errors.New("key must be a regular file")
	}
	mask := os.FileMode(0022)
	if private {
		mask = 0077
	}
	if before.Mode().Perm()&mask != 0 || before.Size() < 1 || before.Size() > int64(limit) {
		return nil, errors.New("invalid key file permissions or size")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	after, err := f.Stat()
	if err != nil || !os.SameFile(before, after) || after.Size() != before.Size() || after.Mode() != before.Mode() {
		return nil, errors.New("key changed while opening")
	}
	data := make([]byte, before.Size())
	_, err = io.ReadFull(f, data)
	return data, err
}
