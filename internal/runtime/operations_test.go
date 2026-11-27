package runtime

import (
	"context"
	"testing"
	"time"

	"example.org/agent-runtime/internal/machine"
	"example.org/agent-runtime/pkg/api"
	"example.org/agent-runtime/pkg/protocol"
)

type countedBackend struct{ starts, stops int }

func (b *countedBackend) Start(context.Context, api.Machine) (*protocol.Client, error) {
	b.starts++
	return nil, nil
}
func (b *countedBackend) Stop(context.Context, string) error {
	b.stops++
	return nil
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
