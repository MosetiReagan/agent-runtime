package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"example.org/agent-runtime/internal/lifecycle"
	"example.org/agent-runtime/internal/machine"
	"example.org/agent-runtime/internal/security"
	"example.org/agent-runtime/internal/virtualization"
	"example.org/agent-runtime/pkg/api"
	"example.org/agent-runtime/pkg/protocol"
	"sync"
	"time"
)

type Engine struct {
	Store       *machine.Store
	Backend     virtualization.Backend
	mu          sync.Mutex
	MaxCPU      int
	MaxMemoryMB int
}

func (e *Engine) transition(m *api.Machine, state api.State) error {
	if err := lifecycle.Validate(m.State, state); err != nil {
		return err
	}
	m.State = state
	m.Generation++
	m.UpdatedAt = time.Now().UTC()
	return e.Store.Save(*m)
}
func (e *Engine) Create(ctx context.Context, tenant, key string, req api.CreateRequest) (api.Machine, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !security.ID(tenant) || len(key) < 1 || len(key) > 128 {
		return api.Machine{}, errors.New("valid tenant and Idempotency-Key required")
	}
	if err := security.ValidateCreate(req); err != nil {
		return api.Machine{}, err
	}
	data, _ := json.Marshal(req)
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	list, err := e.Store.List("")
	if err != nil {
		return api.Machine{}, err
	}
	cpu, mem := 0, 0
	for _, m := range list {
		if m.Tenant == tenant && m.IdempotencyKey == key {
			if m.RequestDigest != digest {
				return api.Machine{}, errors.New("idempotency conflict")
			}
			return m, nil
		}
		if m.State != api.Destroyed {
			cpu += m.Resources.CPU
			mem += m.Resources.MemoryMB
		}
	}
	if cpu+req.Resources.CPU > e.MaxCPU || mem+req.Resources.MemoryMB > e.MaxMemoryMB {
		return api.Machine{}, errors.New("node capacity exceeded")
	}
	id, err := security.RandomID()
	if err != nil {
		return api.Machine{}, err
	}
	now := time.Now().UTC()
	m := api.Machine{ID: id, Tenant: tenant, Template: req.Template, Resources: req.Resources, Persistence: req.Persistence, State: api.Creating, Generation: 1, CreatedAt: now, UpdatedAt: now, IdempotencyKey: key, RequestDigest: digest}
	if err = e.Store.Save(m); err != nil {
		return m, err
	}
	if err = e.transition(&m, api.Starting); err != nil {
		return m, err
	}
	if _, err = e.Backend.Start(ctx, m); err != nil {
		m.LastError = err.Error()
		e.transition(&m, api.Failed)
		return m, err
	}
	err = e.transition(&m, api.Running)
	return m, err
}
func (e *Engine) Action(ctx context.Context, id, tenant, action string) (api.Machine, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	m, err := e.Store.Get(id, tenant)
	if err != nil {
		return m, err
	}
	switch action {
	case "start":
		if m.State == api.Running {
			return m, nil
		}
		if err = e.transition(&m, api.Starting); err != nil {
			return m, err
		}
		_, err = e.Backend.Start(ctx, m)
		if err == nil {
			err = e.transition(&m, api.Running)
		}
	case "stop":
		if m.State == api.Stopped {
			return m, nil
		}
		if err = e.transition(&m, api.Stopping); err != nil {
			return m, err
		}
		err = e.Backend.Stop(ctx, id)
		if err == nil {
			err = e.transition(&m, api.Stopped)
		}
	case "delete":
		if m.State == api.Destroyed {
			return m, nil
		}
		if err = e.transition(&m, api.Destroying); err != nil {
			return m, err
		}
		err = e.Backend.Destroy(ctx, id)
		if err == nil {
			err = e.transition(&m, api.Destroyed)
		}
	default:
		return m, errors.New("unsupported action")
	}
	if err != nil {
		m.LastError = err.Error()
		e.transition(&m, api.Failed)
	}
	return m, err
}
func (e *Engine) Guest(id, tenant string) (*protocol.Client, error) {
	m, err := e.Store.Get(id, tenant)
	if err != nil {
		return nil, err
	}
	if m.State != api.Running {
		return nil, errors.New("machine not running")
	}
	g := e.Backend.Guest(id)
	if g == nil {
		return nil, errors.New("guest unavailable")
	}
	return g, nil
}
func (e *Engine) Reconcile(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	list, err := e.Store.List("")
	if err != nil {
		return
	}
	for _, m := range list {
		if m.State == api.Running && !e.Backend.Alive(m.ID) {
			m.LastError = "VMM unavailable; orphan adoption requires operator reconciliation"
			e.transition(&m, api.Failed)
		}
	}
}

// WithStopped serializes disk mutations with lifecycle operations.
func (e *Engine) WithStopped(id, tenant string, fn func(api.Machine) error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	m, err := e.Store.Get(id, tenant)
	if err != nil {
		return err
	}
	if m.State != api.Stopped {
		return errors.New("machine must be stopped")
	}
	return fn(m)
}
