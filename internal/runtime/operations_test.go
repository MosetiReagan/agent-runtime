package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MosetiReagan/runstead/internal/machine"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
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

func TestFailedCreateReplayKeepsErrorAndReservation(t *testing.T) {
	store, err := machine.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	backend := &countedBackend{startErr: errors.New("fixture failure")}
	engine := &Engine{Store: store, Backend: backend, MaxCPU: 1, MaxMemoryMB: 256}
	req := api.CreateRequest{Template: "default", Resources: api.Resources{CPU: 1, MemoryMB: 256, DiskGB: 1}}
	first, err := engine.Create(context.Background(), "owner", "create-key", req)
	if !errors.Is(err, ErrProvisioning) || first.State != api.Failed {
		t.Fatalf("initial create = %s, %v", first.State, err)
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

func TestReconcileRetriesPersistedCleanup(t *testing.T) {
	store, err := machine.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now()
	if err := store.Save(context.Background(), api.Machine{ID: "machine", Tenant: "owner", State: api.Running, CreatedAt: now, UpdatedAt: now}); err != nil {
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
	result, err = store.Get(context.Background(), "machine", "owner")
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
	if err := store.Save(context.Background(), api.Machine{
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
	operations, err := store.Operations(context.Background(), "machine-1", 5)
	if err != nil || len(operations) != 1 || operations[0].Status != "SUCCEEDED" || operations[0].KeyHash != "" {
		t.Fatalf("operation history = %#v, %v", operations, err)
	}
}
