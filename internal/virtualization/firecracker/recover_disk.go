package firecracker

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
)

func (b *Backend) PrepareRestore(ctx context.Context, m api.Machine) error {
	if m.State != api.Stopped || !security.ID(m.ID) {
		return errors.New("backup recovery requires an owned stopped machine")
	}
	release, err := b.operations.Lock(ctx, m.ID)
	if err != nil {
		return err
	}
	defer release()
	r, err := b.readReceipt(m.ID)
	if errors.Is(err, os.ErrNotExist) {
		if err = b.checkLegacyJail(m.ID); err != nil {
			return err
		}
		r, err = b.reserveIdentity(m.ID)
	}
	if err != nil {
		return err
	}
	proc, err := b.process(r)
	if err != nil {
		return err
	}
	if proc != nil {
		proc.Close()
		return errors.New("cannot restore over a live VMM")
	}
	digest, _, err := b.selectImage(m.Tenant, m.Template, r.ImageID, false)
	if err != nil {
		return err
	}
	if r.JailBase != b.binary() {
		return errors.New("configured Firecracker executable does not match the recovery jail")
	}
	r.ImageID = digest
	if err := b.saveReceipt(m.ID, r); err != nil {
		return err
	}
	jail := b.jail(m.ID)
	if err := os.MkdirAll(filepath.Dir(jail), 0700); err != nil {
		return err
	}
	if err := trustedDirectory(filepath.Dir(jail)); err != nil {
		return err
	}
	if err := os.Mkdir(jail, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(jail)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return errors.New("invalid recovery jail")
	}
	return nil
}
