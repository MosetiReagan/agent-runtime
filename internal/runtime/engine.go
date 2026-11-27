package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"example.org/agent-runtime/internal/lifecycle"
	"example.org/agent-runtime/internal/machine"
	"example.org/agent-runtime/internal/security"
	"example.org/agent-runtime/internal/virtualization"
	"example.org/agent-runtime/pkg/api"
	"example.org/agent-runtime/pkg/protocol"
)

type Engine struct {
	Store       *machine.Store
	Backend     virtualization.Backend
	mu          sync.Mutex
	MaxCPU      int
	MaxMemoryMB int
	MaxDiskGB   int
}

func (e *Engine) transition(m *api.Machine, state api.State) error {
	if err := lifecycle.Validate(m.State, state); err != nil {
		return err
	}
	next := *m
	next.State = state
	next.Generation++
	next.UpdatedAt = time.Now().UTC()
	if state != api.Failed {
		next.LastError = ""
	}
	if err := e.Store.Save(next); err != nil {
		return err
	}
	*m = next
	return nil
}

func (e *Engine) fail(m *api.Machine, cause error) error {
	m.LastError = cause.Error()
	return errors.Join(cause, e.transition(m, api.Failed))
}
func (e *Engine) Create(ctx context.Context, tenant, key string, req api.CreateRequest) (api.Machine, error) {
	return e.create(ctx, tenant, key, "", req)
}

// CreateAssigned uses the control plane's durable machine identifier. Only the
// enrolled node dispatcher calls it, after receiving a lease for this machine.
func (e *Engine) CreateAssigned(ctx context.Context, tenant, id string, req api.CreateRequest) (api.Machine, error) {
	if !security.ID(id) {
		return api.Machine{}, errors.New("invalid assigned machine ID")
	}
	return e.create(ctx, tenant, "hosted-"+id, id, req)
}

func (e *Engine) create(ctx context.Context, tenant, key, assigned string, req api.CreateRequest) (api.Machine, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return api.Machine{}, err
	}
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
	cpu, mem, disk := 0, 0, 0
	for _, m := range list {
		if assigned != "" && m.ID == assigned && (m.Tenant != tenant || m.IdempotencyKey != key) {
			return api.Machine{}, errors.New("assigned machine ID conflict")
		}
		if m.Tenant == tenant && m.IdempotencyKey == key {
			if m.RequestDigest != digest || (assigned != "" && m.ID != assigned) {
				return api.Machine{}, errors.New("idempotency conflict")
			}
			if assigned != "" && (m.State == api.Creating || m.State == api.Starting || m.State == api.Recovering) {
				err := e.reconcileMachine(ctx, &m)
				return m, err
			}
			return m, nil
		}
		if m.State != api.Destroyed {
			cpu += m.Resources.CPU
			mem += m.Resources.MemoryMB
			disk += m.Resources.DiskGB
		}
	}
	if cpu+req.Resources.CPU > e.MaxCPU || mem+req.Resources.MemoryMB > e.MaxMemoryMB ||
		(e.MaxDiskGB > 0 && disk+req.Resources.DiskGB > e.MaxDiskGB) {
		return api.Machine{}, errors.New("node capacity exceeded")
	}
	id := assigned
	if id == "" {
		id, err = security.RandomID()
		if err != nil {
			return api.Machine{}, err
		}
	}
	now := time.Now().UTC()
	m := api.Machine{ID: id, Tenant: tenant, Template: req.Template, Resources: req.Resources, Persistence: req.Persistence, State: api.Creating, Generation: 1, CreatedAt: now, UpdatedAt: now, IdempotencyKey: key, RequestDigest: digest}
	if err = e.Store.Save(m); err != nil {
		return m, err
	}
	err = e.perform(ctx, &m, "start")
	return m, err
}
func (e *Engine) Action(ctx context.Context, id, tenant, action string) (api.Machine, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return api.Machine{}, err
	}
	m, err := e.Store.Get(id, tenant)
	if err != nil {
		return m, err
	}
	if action == "restart" {
		if err := e.perform(ctx, &m, "stop"); err != nil {
			return m, err
		}
		action = "start"
	}
	err = e.perform(ctx, &m, action)
	return m, err
}

func (e *Engine) perform(ctx context.Context, m *api.Machine, action string) error {
	var interim, target api.State
	var operate func() error
	switch action {
	case "start":
		interim, target = api.Starting, api.Running
		operate = func() error {
			_, err := e.Backend.Start(ctx, *m)
			return err
		}
	case "stop":
		interim, target = api.Stopping, api.Stopped
		operate = func() error { return e.Backend.Stop(ctx, m.ID) }
	case "delete":
		interim, target = api.Destroying, api.Destroyed
		operate = func() error { return e.Backend.Destroy(ctx, m.ID) }
	default:
		return errors.New("unsupported action")
	}
	if m.State == target {
		return nil
	}
	if m.State != interim {
		if err := e.transition(m, interim); err != nil {
			return err
		}
	}
	if err := operate(); err != nil {
		return e.fail(m, err)
	}
	return e.transition(m, target)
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
		slog.Error("list machines for reconciliation", "error", err)
		return
	}
	for _, m := range list {
		if ctx.Err() != nil {
			return
		}
		if err := e.reconcileMachine(ctx, &m); err != nil {
			slog.Error("reconcile machine", "id", m.ID, "error", err)
		}
	}
}

func (e *Engine) reconcileMachine(ctx context.Context, m *api.Machine) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	switch m.State {
	case api.Creating:
		return e.fail(m, errors.New("interrupted before guest provisioning"))
	case api.Starting, api.Running, api.Recovering:
		ready, err := e.Backend.Recover(ctx, m.ID)
		if err != nil {
			// A process with uncertain identity or an unavailable guest must
			// stay intact until it can be checked again or explicitly stopped.
			return err
		}
		if ready {
			if m.State != api.Running {
				return e.transition(m, api.Running)
			}
			return nil
		}
		cleanup := e.Backend.Stop(ctx, m.ID)
		return e.fail(m, errors.Join(errors.New("authenticated VMM unavailable"), cleanup))
	case api.Stopping:
		return e.perform(ctx, m, "stop")
	case api.Destroying:
		return e.perform(ctx, m, "delete")
	}
	return nil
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
