// Package machine implements node metadata using atomic files or PostgreSQL.
package machine

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

var ErrNotFound = errors.New("machine not found")

type Repository interface {
	Get(ctx context.Context, id, tenant string) (api.Machine, error)
	List(ctx context.Context, tenant string) ([]api.Machine, error)
	ListPage(ctx context.Context, tenant, after string, count int) ([]api.Machine, error)
	Save(ctx context.Context, m api.Machine) error
	Operation(ctx context.Context, id, keyHash string) (api.Operation, error)
	SaveOperation(ctx context.Context, id string, operation api.Operation) error
	Operations(ctx context.Context, id string, limit int) ([]api.Operation, error)
	Close() error
}

type Store struct {
	mu   sync.Mutex
	root string
	lock *os.File
}

func Open(root string) (*Store, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("store directory must be absolute")
	}
	if e := os.MkdirAll(root, 0700); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(filepath.Join(root, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, e
	}
	return &Store{root: root, lock: f}, nil
}
func (s *Store) Close() error { return s.lock.Close() }
func (s *Store) Save(ctx context.Context, m api.Machine) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !security.ID(m.ID) || !security.ID(m.Tenant) {
		return errors.New("invalid metadata identity")
	}
	b, e := json.Marshal(m)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(s.root, ".metadata-")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(name, filepath.Join(s.root, m.ID+".json")); e != nil {
		return e
	}
	d, e := os.Open(s.root)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func (s *Store) Get(ctx context.Context, id, tenant string) (api.Machine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !security.ID(id) {
		return api.Machine{}, ErrNotFound
	}
	b, e := os.ReadFile(filepath.Join(s.root, id+".json"))
	if os.IsNotExist(e) {
		return api.Machine{}, ErrNotFound
	}
	if e != nil {
		return api.Machine{}, e
	}
	var m api.Machine
	if e = json.Unmarshal(b, &m); e != nil {
		return m, e
	}
	if tenant != "" && m.Tenant != tenant {
		return api.Machine{}, ErrNotFound
	}
	return m, nil
}
func (s *Store) List(ctx context.Context, tenant string) ([]api.Machine, error) {
	return s.ListPage(ctx, tenant, "", 0)
}

func (s *Store) ListPage(ctx context.Context, tenant, after string, count int) ([]api.Machine, error) {
	entries, e := os.ReadDir(s.root)
	if e != nil {
		return nil, e
	}
	out := []api.Machine{}
	for _, f := range entries {
		if filepath.Ext(f.Name()) != ".json" {
			continue
		}
		id := f.Name()[:len(f.Name())-5]
		if id <= after {
			continue
		}
		m, e := s.Get(ctx, id, tenant)
		if errors.Is(e, ErrNotFound) {
			continue
		}
		if e != nil {
			return nil, e
		}
		out = append(out, m)
		if count > 0 && len(out) == count {
			break
		}
	}
	return out, nil
}
