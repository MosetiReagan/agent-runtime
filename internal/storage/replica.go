package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/MosetiReagan/runstead/pkg/api"
)

func (b *Backups) Replicate(ctx context.Context) error {
	if b.replica == "" {
		return nil
	}
	info, err := os.Lstat(b.replica)
	if err != nil || !info.IsDir() {
		return errors.New("backup replica directory unavailable")
	}
	return b.walk(ctx, b.root, func(path string, meta api.Backup) error {
		if !meta.ExpiresAt.After(time.Now()) {
			return nil
		}
		relative, err := filepath.Rel(b.root, path)
		if err != nil {
			return err
		}
		return replicateFile(ctx, path, filepath.Join(b.replica, relative), b.replica)
	})
}

func replicateFile(ctx context.Context, src, dst, replicaRoot string) error {
	if _, err := os.Lstat(dst); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	input, info, err := openDisk(src)
	if err != nil {
		return err
	}
	defer input.Close()
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	output, err := os.CreateTemp(dir, ".replica-*")
	if err != nil {
		return err
	}
	defer output.Close()
	defer os.Remove(output.Name())
	n, err := io.Copy(output, cancelReader{ctx, input})
	if err != nil {
		return err
	}
	if n != info.Size() {
		return errors.New("backup changed while being copied")
	}
	if err := output.Sync(); err != nil {
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	if err := os.Link(output.Name(), dst); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return errors.Join(SyncDirectory(dir), SyncDirectory(filepath.Dir(dir)), SyncDirectory(replicaRoot))
}

type cancelReader struct {
	context.Context
	io.Reader
}

func (r cancelReader) Read(data []byte) (int, error) {
	if err := r.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(data)
}
