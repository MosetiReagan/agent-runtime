// Package storage implements stopped-filesystem checkpoints and backups.
package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
)

type Store struct{ Root string }

func storageDirectory(root, tenant, id string) (string, error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || !security.ID(tenant) || !security.ID(id) {
		return "", errors.New("invalid storage directory or identity")
	}
	return filepath.Join(root, tenant, id), nil
}

func copyDigest(ctx context.Context, out, in *os.File, size int64) (string, error) {
	hash := sha256.New()
	reader := newDiskReader(in)
	data := make([]byte, diskBlock)
	for offset := int64(0); offset < size; offset += int64(len(data)) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		block := data[:min(int64(len(data)), size-offset)]
		hole, err := reader.read(offset, block)
		if err != nil {
			return "", err
		}
		if hole {
			block = reader.zero[:len(block)]
		} else if _, err := out.WriteAt(block, offset); err != nil {
			return "", err
		}
		_, _ = hash.Write(block)
	}
	if err := out.Truncate(size); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (s Store) Create(ctx context.Context, m api.Machine, disk string) (api.Checkpoint, error) {
	if m.State != api.Stopped {
		return api.Checkpoint{}, errors.New("checkpoint requires stopped machine")
	}
	dir, err := storageDirectory(s.Root, m.Tenant, m.ID)
	if err != nil {
		return api.Checkpoint{}, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return api.Checkpoint{}, err
	}
	in, info, err := openDisk(disk)
	if err != nil {
		return api.Checkpoint{}, err
	}
	defer in.Close()
	if info.Size() <= 0 || info.Size() > int64(m.Resources.DiskGB)<<30 {
		return api.Checkpoint{}, errors.New("disk exceeds machine allocation or is empty")
	}
	id, err := security.RandomID()
	if err != nil {
		return api.Checkpoint{}, err
	}
	out, err := os.CreateTemp(dir, ".checkpoint-*")
	if err != nil {
		return api.Checkpoint{}, err
	}
	defer out.Close()
	defer os.Remove(out.Name())
	digest, err := copyDigest(ctx, out, in, info.Size())
	if err != nil {
		return api.Checkpoint{}, err
	}
	if err := out.Sync(); err != nil {
		return api.Checkpoint{}, err
	}
	if err := out.Close(); err != nil {
		return api.Checkpoint{}, err
	}
	image := filepath.Join(dir, id+".disk")
	if err := os.Link(out.Name(), image); err != nil {
		return api.Checkpoint{}, err
	}
	checkpoint := api.Checkpoint{
		ID: id, MachineID: m.ID, SHA256: digest, Size: info.Size(), CreatedAt: time.Now().UTC(), Kind: "filesystem",
	}
	metadata, err := json.Marshal(checkpoint)
	if err == nil {
		err = WritePrivateFile(filepath.Join(dir, id+".json"), metadata)
	}
	// A directory fsync error can be returned after metadata publication.
	// Retain the disk in that case so a visible checkpoint remains valid.
	if err != nil {
		if _, statErr := os.Lstat(filepath.Join(dir, id+".json")); errors.Is(statErr, os.ErrNotExist) {
			_ = os.Remove(image)
		}
	}
	return checkpoint, err
}

func (s Store) List(m api.Machine) ([]api.Checkpoint, error) {
	dir, err := storageDirectory(s.Root, m.Tenant, m.ID)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []api.Checkpoint{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []api.Checkpoint{}
	for _, f := range entries {
		id, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok {
			continue
		}
		c, err := readCheckpoint(dir, m.ID, id)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// Delete withdraws the metadata before removing the data. A retry reclaims the
// data even if the supervisor stopped after withdrawing the metadata.
func (s Store) Delete(m api.Machine, id string) error {
	if m.State != api.Stopped || !security.ID(id) {
		return errors.New("valid checkpoint deletion requires a stopped machine")
	}
	dir, err := storageDirectory(s.Root, m.Tenant, m.ID)
	if err != nil {
		return err
	}
	if _, err := readCheckpoint(dir, m.ID, id); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, ext := range []string{".json", ".disk"} {
		if err := os.Remove(filepath.Join(dir, id+ext)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := SyncDirectory(dir); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
	}
	return nil
}

func readCheckpoint(directory, machine, id string) (api.Checkpoint, error) {
	var c api.Checkpoint
	if !security.ID(id) {
		return c, errors.New("invalid checkpoint identifier")
	}
	data, err := os.ReadFile(filepath.Join(directory, id+".json"))
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, err
	}
	if c.MachineID != machine || c.ID != id || c.Kind != "filesystem" {
		return c, errors.New("checkpoint identity mismatch")
	}
	return c, nil
}

func (s Store) Restore(ctx context.Context, m api.Machine, id, disk string) error {
	if m.State != api.Stopped {
		return errors.New("restore requires a stopped machine")
	}
	dir, err := storageDirectory(s.Root, m.Tenant, m.ID)
	if err != nil {
		return err
	}
	checkpoint, err := readCheckpoint(dir, m.ID, id)
	if err != nil {
		return err
	}
	in, info, err := openDisk(filepath.Join(dir, id+".disk"))
	if err != nil {
		return err
	}
	defer in.Close()
	if info.Size() != checkpoint.Size || checkpoint.Size <= 0 || checkpoint.Size > int64(m.Resources.DiskGB)<<30 {
		return errors.New("checkpoint size exceeds allocation or differs from its metadata")
	}
	return replaceDisk(ctx, disk, func(out *os.File) error {
		digest, err := copyDigest(ctx, out, in, checkpoint.Size)
		if err != nil {
			return err
		}
		if digest != checkpoint.SHA256 {
			return errors.New("checkpoint integrity mismatch")
		}
		return nil
	})
}
