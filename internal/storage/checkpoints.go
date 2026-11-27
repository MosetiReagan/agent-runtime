// Package storage implements stopped-filesystem checkpoints, never RAM snapshots.
package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"example.org/agent-runtime/internal/security"
	"example.org/agent-runtime/pkg/api"
	"io"
	"os"
	"path/filepath"
	"time"
)

type Store struct{ Root string }

func (s Store) directory(tenant, id string) (string, error) {
	if !security.ID(tenant) || !security.ID(id) {
		return "", errors.New("invalid storage identity")
	}
	return filepath.Join(s.Root, tenant, id), nil
}
func copyDigest(ctx context.Context, src, dst string) (string, int64, error) {
	in, e := os.Open(src)
	if e != nil {
		return "", 0, e
	}
	defer in.Close()
	info, e := in.Stat()
	if e != nil || !info.Mode().IsRegular() {
		return "", 0, errors.New("regular disk required")
	}
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", 0, e
	}
	defer out.Close()
	hash := sha256.New()
	buf := make([]byte, 1<<20)
	var size int64
	for {
		if e = ctx.Err(); e != nil {
			return "", size, e
		}
		n, er := in.Read(buf)
		if n > 0 {
			if _, e = io.MultiWriter(out, hash).Write(buf[:n]); e != nil {
				return "", size, e
			}
			size += int64(n)
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			return "", size, er
		}
	}
	if e = out.Sync(); e != nil {
		return "", size, e
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}
func (s Store) Create(ctx context.Context, m api.Machine, disk string) (api.Checkpoint, error) {
	if m.State != api.Stopped {
		return api.Checkpoint{}, errors.New("checkpoint requires stopped machine")
	}
	dir, e := s.directory(m.Tenant, m.ID)
	if e != nil {
		return api.Checkpoint{}, e
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return api.Checkpoint{}, e
	}
	id, e := security.RandomID()
	if e != nil {
		return api.Checkpoint{}, e
	}
	digest, size, e := copyDigest(ctx, disk, filepath.Join(dir, id+".disk"))
	if e != nil {
		os.Remove(filepath.Join(dir, id+".disk"))
		return api.Checkpoint{}, e
	}
	c := api.Checkpoint{ID: id, MachineID: m.ID, SHA256: digest, Size: size, CreatedAt: time.Now().UTC(), Kind: "filesystem"}
	b, _ := json.Marshal(c)
	e = os.WriteFile(filepath.Join(dir, id+".json"), b, 0600)
	return c, e
}
func (s Store) List(m api.Machine) ([]api.Checkpoint, error) {
	dir, e := s.directory(m.Tenant, m.ID)
	if e != nil {
		return nil, e
	}
	entries, e := os.ReadDir(dir)
	if os.IsNotExist(e) {
		return []api.Checkpoint{}, nil
	}
	if e != nil {
		return nil, e
	}
	out := []api.Checkpoint{}
	for _, f := range entries {
		if filepath.Ext(f.Name()) != ".json" {
			continue
		}
		b, e := os.ReadFile(filepath.Join(dir, f.Name()))
		if e != nil {
			return nil, e
		}
		var c api.Checkpoint
		if e = json.Unmarshal(b, &c); e != nil {
			return nil, e
		}
		if c.MachineID != m.ID {
			return nil, errors.New("checkpoint owner mismatch")
		}
		out = append(out, c)
	}
	return out, nil
}
func (s Store) Restore(ctx context.Context, m api.Machine, id, disk string) error {
	if m.State != api.Stopped || !security.ID(id) {
		return errors.New("restore requires stopped machine and valid checkpoint")
	}
	dir, e := s.directory(m.Tenant, m.ID)
	if e != nil {
		return e
	}
	b, e := os.ReadFile(filepath.Join(dir, id+".json"))
	if e != nil {
		return e
	}
	var c api.Checkpoint
	if e = json.Unmarshal(b, &c); e != nil {
		return e
	}
	if c.MachineID != m.ID || c.ID != id {
		return errors.New("checkpoint identity mismatch")
	}
	temp := disk + ".restore-" + id
	digest, size, e := copyDigest(ctx, filepath.Join(dir, id+".disk"), temp)
	defer os.Remove(temp)
	if e != nil {
		return e
	}
	if digest != c.SHA256 || size != c.Size {
		return errors.New("checkpoint integrity mismatch")
	}
	return os.Rename(temp, disk)
}
