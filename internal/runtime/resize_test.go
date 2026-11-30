package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MosetiReagan/runstead/internal/machine"
	"github.com/MosetiReagan/runstead/pkg/api"
)

type resizeBackend struct {
	countedBackend
	phase            string
	disk, filesystem int
}

func (b *resizeBackend) ValidateDiskResize(api.Machine) error { return nil }
func (b *resizeBackend) ResizeDisk(ctx context.Context, m api.Machine) error {
	if b.phase == "before-growth" {
		return errors.New("crash before growth")
	}
	b.disk = max(b.disk, m.Resources.DiskGB)
	if b.phase == "after-growth" {
		return errors.New("crash after growth")
	}
	b.filesystem = max(b.filesystem, m.Resources.DiskGB)
	if b.phase == "after-filesystem" {
		return errors.New("lost expansion response")
	}
	return ctx.Err()
}

type lostConfirmation struct {
	machine.Repository
	fail bool
}

func (s *lostConfirmation) Save(ctx context.Context, m api.Machine) error {
	if s.fail && m.DiskConfirmedGB == 3 && !m.DiskResizePending {
		s.fail = false
		return errors.New("crash before confirmation acknowledgement")
	}
	return s.Repository.Save(ctx, m)
}

func TestResizeCrashPhasesRetainCapacityAndReconcile(t *testing.T) {
	for _, phase := range []string{"before-growth", "after-growth", "after-filesystem", "before-acknowledgement"} {
		t.Run(phase, func(t *testing.T) {
			ctx := context.Background()
			store, err := machine.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			now := time.Now()
			original := api.Machine{ID: "workspace", Tenant: "owner", Generation: 1, State: api.Stopped,
				Resources: api.Resources{CPU: 1, MemoryMB: 256, DiskGB: 1}, CreatedAt: now, UpdatedAt: now}
			if err := store.Save(ctx, original); err != nil {
				t.Fatal(err)
			}
			backend := &resizeBackend{phase: phase, disk: 1, filesystem: 1}
			metadata := &lostConfirmation{Repository: store, fail: phase == "before-acknowledgement"}
			e := &Engine{Store: metadata, Backend: backend, MaxDiskGB: 4}
			if _, err := e.ResizeDisk(ctx, "workspace", "owner", 3); err == nil {
				t.Fatal("injected failure was lost")
			}
			persisted, err := store.Get(ctx, "workspace", "owner")
			if err != nil || !persisted.DiskResizePending || persisted.Resources.DiskGB != 3 || persisted.DiskConfirmedGB != 1 {
				t.Fatalf("unsafe accounting after failure: %+v %v", persisted, err)
			}
			_, err = e.Create(ctx, "owner", "another", api.CreateRequest{Template: "default", Resources: api.Resources{CPU: 1, MemoryMB: 256, DiskGB: 2}})
			if !errors.Is(err, ErrCapacityExceeded) {
				t.Fatalf("overcommit allowed: %v", err)
			}
			backend.phase = ""
			e.Reconcile(ctx)
			persisted, err = store.Get(ctx, "workspace", "owner")
			if err != nil || persisted.DiskResizePending || persisted.DiskConfirmedGB != 3 || backend.disk != 3 || backend.filesystem != 3 {
				t.Fatalf("reconciliation failed: %+v %v", persisted, err)
			}
			if _, err := e.ResizeDisk(ctx, "workspace", "owner", 3); err != nil {
				t.Fatal("retry is not idempotent", err)
			}
		})
	}
}
