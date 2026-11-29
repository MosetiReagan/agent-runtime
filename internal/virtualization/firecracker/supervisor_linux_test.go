//go:build linux && amd64

package firecracker

import (
	"context"
	"testing"
	"time"

	"example.org/agent-runtime/internal/artifacts"
)

func TestProcessReceiptForControlledProcess(t *testing.T) {
	b := &Backend{stateDir: t.TempDir(), bootID: "test-boot",
		manifest: artifacts.Manifest{Artifacts: map[string]artifacts.Artifact{"jailer": {Path: "/bin/sleep"}}}}
	done, err := b.launch("owned-test", receipt{UID: 1000, GID: 1000, JailBase: "firecracker"}, "", []string{"10"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := b.readReceipt("owned-test")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer b.terminate(ctx, r)
	stale := r
	stale.Start++
	if fd, err := b.process(stale); err != nil || fd != nil {
		t.Fatalf("incorrect process identity accepted = %v, %v", fd, err)
	}
	if err := b.terminate(ctx, r); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done.done:
	case <-ctx.Done():
		t.Fatal("owned process was not reaped")
	}
}
