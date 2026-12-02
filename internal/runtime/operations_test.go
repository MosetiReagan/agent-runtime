package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.org/agent-runtime/internal/machine"
	"example.org/agent-runtime/pkg/api"
	"example.org/agent-runtime/pkg/protocol"
)

type countedBackend struct {
	starts, stops     int
	startErr, stopErr error
}

func (b *countedBackend) Start(context.Context, api.Machine) (*protocol.Client, error) {
	b.starts++
	return nil, b.startErr
}
func (b *countedBackend) Stop(context.Context, string) error {
	b.stops++
	return b.stopErr
}

func TestFailedCreateReplayKeepsErrorAfterCleanup(t *testing.T) {
	store, err := machine.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	backend := &countedBackend{startErr: errors.New("fixture failure")}
	engine := &Engine{Store: store, Backend: backend, MaxCPU: 1, MaxMemoryMB: 256}
	req := api.CreateRequest{Template: "default", Resources: api.Resources{CPU: 1, MemoryMB: 256, DiskGB: 1}}
	first, err := engine.Create(context.Background(), "owner", "create-key", req)
	if !errors.Is(err, ErrProvisioning) || first.State != api.Destroyed || !first.ProvisioningFailed {
		t.Fatalf("initial create = %s, %v", first.State, err)
	}
	if first.Public().ProvisioningFailed {
		t.Fatal("internal provisioning cleanup state leaked through the public machine record")
	}
	replayed, err := engine.Create(context.Background(), "owner", "create-key", req)
	if !errors.Is(err, ErrProvisioning) || replayed.ID != first.ID || backend.starts != 1 {
		t.Fatalf("replay = %s, %v, starts=%d", replayed.ID, err, backend.starts)
	}
	req.Resources.DiskGB++
	if _, err := engine.Create(context.Background(), "owner", "create-key", req); !errors.Is(err, ErrCreateConflict) {
		t.Fatalf("changed request = %v", err)
	}
}

type retryProvisionBackend struct {
	starts          int
	destroys        int
	startFailures   int
	destroyFailures int
}

func (b *retryProvisionBackend) Start(context.Context, api.Machine) (*protocol.Client, error) {
	b.starts++
	if b.startFailures > 0 {
		b.startFailures--
		return nil, errors.New("fixture start failure")
	}
	return nil, nil
}
func (b *retryProvisionBackend) Stop(context.Context, string) error { return nil }
func (b *retryProvisionBackend) Destroy(context.Context, string) error {
	b.destroys++
	if b.destroyFailures > 0 {
		b.destroyFailures--
		return errors.New("fixture destroy failure")
	}
	return nil
}
func (b *retryProvisionBackend) Recover(context.Context, string) (bool, error) { return false, nil }
func (b *retryProvisionBackend) Guest(string) *protocol.Client                 { return nil }

func TestFailedCreateCleanupRetriesAndReleasesCapacity(t *testing.T) {
	store, err := machine.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	backend := &retryProvisionBackend{startFailures: 1, destroyFailures: 1}
	engine := &Engine{Store: store, Backend: backend, MaxCPU: 1, MaxMemoryMB: 256, MaxDiskGB: 1}
	request := api.CreateRequest{Template: "default", Resources: api.Resources{CPU: 1, MemoryMB: 256, DiskGB: 1}}

	failed, err := engine.Create(context.Background(), "owner", "failed-create", request)
	if !errors.Is(err, ErrProvisioning) || failed.State != api.Destroying || !failed.ProvisioningFailed {
		t.Fatalf("failed create = %+v, %v", failed, err)
	}
	if _, err := engine.Create(context.Background(), "owner", "next-create", request); !errors.Is(err, ErrCapacityExceeded) {
		t.Fatalf("create while cleanup pending = %v, want capacity exceeded", err)
	}

	engine.Reconcile(context.Background())
	cleaned, err := store.Get(failed.ID, "owner")
	if err != nil || cleaned.State != api.Destroyed || !cleaned.ProvisioningFailed || backend.destroys != 2 {
		t.Fatalf("cleanup retry = %+v, %v, destroys=%d", cleaned, err, backend.destroys)
	}
	replayed, err := engine.Create(context.Background(), "owner", "failed-create", request)
	if !errors.Is(err, ErrProvisioning) || replayed.ID != failed.ID || backend.starts != 1 {
		t.Fatalf("failed create replay = %+v, %v, starts=%d", replayed, err, backend.starts)
	}

	created, err := engine.Create(context.Background(), "owner", "next-create", request)
	if err != nil || created.State != api.Running || backend.starts != 2 {
		t.Fatalf("create after cleanup = %+v, %v, starts=%d", created, err, backend.starts)
	}
}

func TestReconcileInterruptedInitialProvisionRetriesCleanupAndReleasesCapacity(t *testing.T) {
	store, err := machine.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now().UTC()
	interrupted := api.Machine{
		ID: "interrupted", Tenant: "owner", Template: "default",
		Resources: api.Resources{CPU: 1, MemoryMB: 256, DiskGB: 1},
		State:     api.Starting, Generation: 1, CreatedAt: now, UpdatedAt: now,
		IdempotencyKey: "interrupted-create",
	}
	if err := store.Save(interrupted); err != nil {
		t.Fatal(err)
	}
	backend := &retryProvisionBackend{startFailures: 1, destroyFailures: 1}
	engine := &Engine{Store: store, Backend: backend, MaxCPU: 1, MaxMemoryMB: 256, MaxDiskGB: 1}

	engine.Reconcile(context.Background())
	failed, err := store.Get(interrupted.ID, "owner")
	if err != nil || failed.State != api.Destroying || !failed.ProvisioningFailed || backend.starts != 1 || backend.destroys != 1 {
		t.Fatalf("reconciled failed start = %+v, %v, starts=%d destroys=%d", failed, err, backend.starts, backend.destroys)
	}
	request := api.CreateRequest{Template: "default", Resources: interrupted.Resources}
	if _, err := engine.Create(context.Background(), "owner", "blocked-create", request); !errors.Is(err, ErrCapacityExceeded) {
		t.Fatalf("create while cleanup pending = %v, want capacity exceeded", err)
	}

	engine.Reconcile(context.Background())
	cleaned, err := store.Get(interrupted.ID, "owner")
	if err != nil || cleaned.State != api.Destroyed || !cleaned.ProvisioningFailed || backend.destroys != 2 {
		t.Fatalf("reconciled cleanup retry = %+v, %v, destroys=%d", cleaned, err, backend.destroys)
	}
	created, err := engine.Create(context.Background(), "owner", "blocked-create", request)
	if err != nil || created.State != api.Running || backend.starts != 2 {
		t.Fatalf("create after reconciled cleanup = %+v, %v, starts=%d", created, err, backend.starts)
	}
}

func TestReconcileRetriesPersistedCleanup(t *testing.T) {
	store, err := machine.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now()
	if err := store.Save(api.Machine{ID: "machine", Tenant: "owner", State: api.Running, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	backend := &countedBackend{stopErr: errors.New("fixture failure")}
	engine := &Engine{Store: store, Backend: backend}
	result, err := engine.ActionKey(context.Background(), "machine", "owner", "stop", "stop-key")
	if err == nil || result.State != api.Stopping || result.ActiveOperation == nil {
		t.Fatalf("failed cleanup = %s, %v, %v", result.State, err, result.ActiveOperation)
	}
	backend.stopErr = nil
	engine.Reconcile(context.Background())
	result, err = store.Get("machine", "owner")
	if err != nil || result.State != api.Stopped || result.ActiveOperation != nil || backend.stops != 2 {
		t.Fatalf("reconciliation = %s, %v, %v, stops=%d", result.State, err, result.ActiveOperation, backend.stops)
	}
}
func (b *countedBackend) Destroy(context.Context, string) error { return nil }
func (b *countedBackend) Recover(context.Context, string) (bool, error) {
	return false, nil
}
func (b *countedBackend) Guest(string) *protocol.Client { return nil }

func TestRestartUsesPersistedPhaseAndIdempotencyKey(t *testing.T) {
	store, err := machine.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	backend := &countedBackend{}
	e := &Engine{Store: store, Backend: backend}
	now := time.Now().Add(-time.Second)
	if err := store.Save(api.Machine{
		ID: "machine-1", Tenant: "owner-1", State: api.Running, Generation: 1,
		CreatedAt: now, UpdatedAt: now, RunStartedAt: &now,
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		m, err := e.ActionKey(context.Background(), "machine-1", "owner-1", "restart", "client-key")
		if err != nil || m.State != api.Running {
			t.Fatalf("restart = %s, %v", m.State, err)
		}
	}
	if backend.starts != 1 || backend.stops != 1 {
		t.Fatalf("started %d, stopped %d", backend.starts, backend.stops)
	}
	operations, err := store.Operations("machine-1", 5)
	if err != nil || len(operations) != 1 || operations[0].Status != "SUCCEEDED" || operations[0].KeyHash != "" {
		t.Fatalf("operation history = %#v, %v", operations, err)
	}
}
