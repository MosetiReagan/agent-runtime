package firecracker

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/internal/storage"
)

func (b *Backend) DiscardDisk(ctx context.Context, id string) error {
	if !security.ID(id) {
		return errors.New("invalid machine ID")
	}
	release, err := b.operations.Lock(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	r, err := b.readReceipt(id)
	if errors.Is(err, os.ErrNotExist) {
		return b.checkLegacyJail(id)
	}
	if err != nil {
		return err
	}
	if r.PID != 0 {
		return errors.New("disk discard requires a stopped VMM")
	}
	jail := b.jailAt(id, r.JailBase)
	if err := os.Remove(filepath.Join(jail, "rootfs.ext4")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	err = storage.SyncDirectory(jail)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
