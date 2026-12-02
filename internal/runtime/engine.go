package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"example.org/agent-runtime/internal/lifecycle"
	"example.org/agent-runtime/internal/machine"
	"example.org/agent-runtime/internal/security"
	"example.org/agent-runtime/internal/syncutil"
	"example.org/agent-runtime/internal/virtualization"
	"example.org/agent-runtime/pkg/api"
	"example.org/agent-runtime/pkg/protocol"
)

type Engine struct {
	Store            machine.Repository
	Backend          virtualization.Backend
	DiskRecovery     func(context.Context, api.Machine, string) error
	admission        sync.Mutex
	machines         syncutil.Keyed
	MaxCPU           int
	MaxMemoryMB      int
	MaxDiskGB        int
	Transitioned     func(api.State)
	ObserveOperation func(string, bool, time.Time, time.Time)
}

type diskDiscarder interface {
	DiscardDisk(context.Context, string) error
}

var (
	errLifecycle        = errors.New("invalid lifecycle transition")
	ErrInvalidCreate    = errors.New("invalid machine creation request")
	ErrCreateConflict   = errors.New("creation idempotency conflict")
	ErrCapacityExceeded = errors.New("node capacity exceeded")
	ErrProvisioning     = errors.New("machine provisioning failed")
)

func (e *Engine) save(m *api.Machine) error {
	next := *m
	if next.State == api.Running && next.RunStartedAt == nil {
		// Preserve the first running timestamp when upgrading old metadata.
		start := next.UpdatedAt
		next.RunStartedAt = &start
	}
	next.Generation++
	next.UpdatedAt = time.Now().UTC()
	if err := e.Store.Save(next); err != nil {
		return err
	}
	*m = next
	return nil
}

func (e *Engine) transition(m *api.Machine, state api.State) error {
	if err := lifecycle.Validate(m.State, state); err != nil {
		return fmt.Errorf("%w: %v", errLifecycle, err)
	}
	next := *m
	now := time.Now().UTC()
	if m.State == api.Running && state != api.Running {
		next.RuntimeMilliseconds = m.RuntimeAt(now)
		next.RunStartedAt = nil
	}
	if m.State != api.Running && state == api.Running {
		next.RunStartedAt = &now
	}
	next.State = state
	if state == api.Destroyed {
		next.DiskResizePending = false
	}
	if state != api.Failed {
		next.LastError = ""
	}
	if err := e.save(&next); err != nil {
		return err
	}
	*m = next
	if e.Transitioned != nil {
		e.Transitioned(state)
	}
	return nil
}

func (e *Engine) fail(m *api.Machine, cause error) error {
	m.LastError = "machine operation failed"
	slog.Warn("runtime backend operation failed", "machine", m.ID, "state", m.State, "error", cause)
	return errors.Join(cause, e.transition(m, api.Failed))
}

func (e *Engine) Create(ctx context.Context, tenant, key string, req api.CreateRequest) (api.Machine, error) {
	return e.create(ctx, tenant, key, "", req)
}

func (e *Engine) CreateAssigned(ctx context.Context, tenant, id string, req api.CreateRequest) (api.Machine, error) {
	if !security.ID(id) {
		return api.Machine{}, errors.New("invalid assigned machine ID")
	}
	return e.create(ctx, tenant, "hosted-"+id, id, req)
}

func (e *Engine) create(ctx context.Context, tenant, key, assigned string, req api.CreateRequest) (api.Machine, error) {
	if !security.ID(tenant) || !security.ValidIdempotencyKey(key) {
		return api.Machine{}, ErrInvalidCreate
	}
	if err := security.ValidateCreate(req); err != nil {
		return api.Machine{}, errors.Join(ErrInvalidCreate, err)
	}
	if _, available := e.Backend.(diskDiscarder); req.DiscardDiskOnStop && !available {
		return api.Machine{}, errors.Join(ErrInvalidCreate, errors.New("backend lacks disposable disks"))
	}
	m, unlock, err := e.reserve(ctx, tenant, key, assigned, req, nil)
	if err != nil {
		return m, err
	}
	if unlock == nil {
		unlock, err = e.machines.Lock(ctx, m.ID)
		if err != nil {
			return m, err
		}
		defer unlock()
		m, err = e.Store.Get(m.ID, tenant)
		if err != nil {
			return m, err
		}
		switch {
		case m.ProvisioningFailed:
			if m.State != api.Destroyed {
				err = e.cleanupFailedProvision(ctx, &m)
			}
			err = errors.Join(ErrProvisioning, err)
		case m.ActiveOperation == nil && (m.State == api.Creating || m.State == api.Starting):
			err = e.provision(ctx, &m)
		case m.State == api.Failed:
			err = ErrProvisioning
		}
		return m, err
	}
	defer unlock()
	err = e.provision(ctx, &m)
	return m, err
}

func (e *Engine) provision(ctx context.Context, m *api.Machine) error {
	if err := e.performProvision(ctx, m); err != nil {
		return errors.Join(ErrProvisioning, err)
	}
	return nil
}

func (e *Engine) cleanupFailedProvision(ctx context.Context, m *api.Machine) error {
	if !m.ProvisioningFailed {
		return errors.New("machine has no failed provisioning cleanup")
	}
	if m.State == api.Destroyed {
		return nil
	}
	if m.State != api.Destroying {
		if err := e.transition(m, api.Destroying); err != nil {
			return err
		}
	}
	if err := e.Backend.Destroy(ctx, m.ID); err != nil {
		return err
	}
	return e.transition(m, api.Destroyed)
}

// reserve serializes admission alone. The acquired machine lock protects a new
// reservation from reconciliation until its initial lifecycle attempt finishes.
func (e *Engine) reserve(ctx context.Context, tenant, key, assigned string, req api.CreateRequest, op *api.Operation) (api.Machine, func(), error) {
	e.admission.Lock()
	defer e.admission.Unlock()
	if err := ctx.Err(); err != nil {
		return api.Machine{}, nil, err
	}
	data, _ := json.Marshal(req)
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	list, err := e.Store.List("")
	if err != nil {
		return api.Machine{}, nil, err
	}
	cpu, mem, disk := 0, 0, 0
	for _, m := range list {
		if assigned != "" && m.ID == assigned && (m.Tenant != tenant || m.IdempotencyKey != key) {
			return api.Machine{}, nil, ErrCreateConflict
		}
		if m.Tenant == tenant && m.IdempotencyKey == key {
			if m.RequestDigest != digest || (assigned != "" && m.ID != assigned) {
				return api.Machine{}, nil, ErrCreateConflict
			}
			return m, nil, nil
		}
		if m.State != api.Destroyed {
			cpu += m.Resources.CPU
			mem += m.Resources.MemoryMB
			disk += m.Resources.DiskGB
		}
	}
	if cpu+req.Resources.CPU > e.MaxCPU || mem+req.Resources.MemoryMB > e.MaxMemoryMB ||
		(e.MaxDiskGB > 0 && disk+req.Resources.DiskGB > e.MaxDiskGB) {
		return api.Machine{}, nil, ErrCapacityExceeded
	}
	id := assigned
	if id == "" {
		id, err = security.RandomID()
		if err != nil {
			return api.Machine{}, nil, err
		}
	}
	unlock, err := e.machines.Lock(ctx, id)
	if err != nil {
		return api.Machine{}, nil, err
	}
	now := time.Now().UTC()
	m := api.Machine{ID: id, Tenant: tenant, Template: req.Template, Resources: req.Resources, Persistence: req.Persistence, Ports: req.Ports,
		DiscardDiskOnStop: req.DiscardDiskOnStop,
		State:             api.Creating, Generation: 1, CreatedAt: now, UpdatedAt: now, IdempotencyKey: key, RequestDigest: digest, ActiveOperation: op}
	if err := e.Store.Save(m); err != nil {
		unlock()
		return m, nil, err
	}
	return m, unlock, nil
}

func (e *Engine) perform(ctx context.Context, m *api.Machine, action string) error {
	return e.performAction(ctx, m, action, false)
}

func (e *Engine) performProvision(ctx context.Context, m *api.Machine) error {
	return e.performAction(ctx, m, "start", true)
}

func (e *Engine) performAction(ctx context.Context, m *api.Machine, action string, initialProvision bool) (result error) {
	start := time.Now()
	if e.ObserveOperation != nil {
		defer func() { e.ObserveOperation(action, result != nil, start, time.Now()) }()
	}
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
		operate = func() error {
			if err := e.Backend.Stop(ctx, m.ID); err != nil {
				return err
			}
			if !m.DiscardDiskOnStop {
				return nil
			}
			backend, ok := e.Backend.(diskDiscarder)
			if !ok {
				return errors.New("backend cannot discard the allocated disk")
			}
			return backend.DiscardDisk(ctx, m.ID)
		}
	case "delete":
		interim, target = api.Destroying, api.Destroyed
		operate = func() error { return e.Backend.Destroy(ctx, m.ID) }
	default:
		return errLifecycle
	}
	if m.State == target {
		return nil
	}
	if m.State == interim {
		if action == "start" {
			ready, err := e.Backend.Recover(ctx, m.ID)
			if err != nil {
				return err
			}
			if ready {
				return e.transition(m, target)
			}
			// A recorded but unfinished boot is owned by this supervisor.
			// Stop it before retrying so the machine has a single VMM.
			if err := e.Backend.Stop(ctx, m.ID); err != nil {
				return err
			}
		}
	} else if err := e.transition(m, interim); err != nil {
		return err
	}
	if err := operate(); err != nil {
		// These requests may be interrupted after changing host state. Leave
		// the durable transition in place so reconciliation can finish cleanup.
		if ctx.Err() != nil || action != "start" {
			return err
		}
		if initialProvision {
			// Persist cleanup intent before touching host resources. Reconciliation
			// can then destroy a partial VM instead of accidentally retrying Start.
			m.ProvisioningFailed = true
			if saveErr := e.save(m); saveErr != nil {
				return errors.Join(err, saveErr)
			}
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
			defer cancel()
			return errors.Join(err, e.cleanupFailedProvision(cleanup, m))
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		if cleanupErr := e.Backend.Stop(cleanup, m.ID); cleanupErr != nil {
			return errors.Join(err, cleanupErr)
		}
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
	list, err := e.Store.List("")
	if err != nil {
		slog.Error("list machines for reconciliation", "error", err)
		return
	}
	var workers sync.WaitGroup
	slots := make(chan struct{}, 4)
	defer workers.Wait()
	for _, candidate := range list {
		switch candidate.State {
		case api.Stopped, api.Destroyed, api.Failed:
			if candidate.ActiveOperation == nil && !candidate.DiskResizePending {
				continue
			}
		}
		select {
		case <-ctx.Done():
			return
		case slots <- struct{}{}:
		}
		id := candidate.ID
		unlock, ok := e.machines.TryLock(id)
		if !ok {
			<-slots
			continue
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() { <-slots }()
			defer unlock()
			m, err := e.Store.Get(id, "")
			if err == nil {
				err = e.reconcileMachine(ctx, &m)
			}
			if err != nil && ctx.Err() == nil {
				slog.Error("reconcile machine", "id", id, "error", err)
			}
		}()
	}
}

func (e *Engine) reconcileMachine(ctx context.Context, m *api.Machine) error {
	timeout := 100 * time.Second
	if m.ActiveOperation != nil && m.ActiveOperation.Action == "recover" {
		timeout = 55 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if m.ProvisioningFailed {
		return e.cleanupFailedProvision(ctx, m)
	}
	if m.ActiveOperation != nil {
		return e.resumeOperation(ctx, m)
	}
	if m.DiskResizePending && (m.State == api.Running || m.State == api.Stopped) {
		return e.finishDiskGrowth(ctx, m)
	}
	switch m.State {
	case api.Creating, api.Starting:
		return e.performProvision(ctx, m)
	case api.Running, api.Recovering:
		ready, err := e.Backend.Recover(ctx, m.ID)
		if err != nil {
			return err
		}
		if ready {
			if m.State != api.Running {
				return e.transition(m, api.Running)
			}
			return nil
		}
		if err := e.Backend.Stop(ctx, m.ID); err != nil {
			if m.State == api.Running {
				return errors.Join(err, e.transition(m, api.Recovering))
			}
			return err
		}
		return e.fail(m, errors.New("authenticated VMM unavailable"))
	case api.Stopping:
		return e.perform(ctx, m, "stop")
	case api.Destroying:
		return e.perform(ctx, m, "delete")
	}
	return nil
}

func (e *Engine) WithStopped(ctx context.Context, id, tenant string, fn func(api.Machine) error) error {
	unlock, err := e.machines.Lock(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	m, err := e.Store.Get(id, tenant)
	if err != nil {
		return err
	}
	if m.State != api.Stopped || m.ActiveOperation != nil {
		return errors.New("machine must be stopped with no pending lifecycle operation")
	}
	return fn(m)
}
