//go:build linux

package firecracker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCgroupCleanupWaitsForFinalThreads(t *testing.T) {
	group := t.TempDir()
	events := filepath.Join(group, "cgroup.events")
	if err := os.WriteFile(events, []byte("populated 1\nfrozen 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- waitCgroupEmpty(ctx, group) }()
	select {
	case err := <-done:
		t.Fatalf("cleanup returned before cgroup drained: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	if err := os.WriteFile(events, []byte("populated 0\nfrozen 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("cleanup did not observe cgroup drain")
	}
}

func TestCgroupCleanupRejectsRemainingTasksAtDeadline(t *testing.T) {
	group := t.TempDir()
	if err := os.WriteFile(filepath.Join(group, "cgroup.events"), []byte("populated 1\nfrozen 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := waitCgroupEmpty(ctx, group); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("populated cgroup was not rejected: %v", err)
	}
}
