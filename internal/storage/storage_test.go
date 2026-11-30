package storage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MosetiReagan/runstead/pkg/api"
)

func testDisk(t *testing.T, initial string) (string, api.Machine) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "disk")
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	return path, api.Machine{ID: "machine", Tenant: "owner", State: api.Stopped, Resources: api.Resources{DiskGB: 1}}
}

func requireDisk(t *testing.T, disk, want string) {
	t.Helper()
	if got, err := os.ReadFile(disk); err != nil || string(got) != want {
		t.Fatalf("disk = %q, %v", got, err)
	}
}

func TestCheckpointRestoreIntegrityAndDeletion(t *testing.T) {
	disk, m := testDisk(t, "original bytes")
	ctx := context.Background()
	s := Store{Root: t.TempDir()}
	cp, err := s.Create(ctx, m, disk)
	if err != nil || cp.Kind != "filesystem" || len(cp.SHA256) != 64 {
		t.Fatalf("checkpoint = %+v, %v", cp, err)
	}
	if err := os.WriteFile(disk, []byte("later contents"), 0600); err != nil {
		t.Fatal(err)
	}
	other := m
	other.Tenant = "other"
	if err := s.Restore(ctx, other, cp.ID, disk); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("foreign checkpoint restore = %v", err)
	}
	if err := s.Restore(ctx, m, cp.ID, disk); err != nil {
		t.Fatal(err)
	}
	requireDisk(t, disk, "original bytes")
	copy := filepath.Join(s.Root, m.Tenant, m.ID, cp.ID+".disk")
	if err := os.WriteFile(copy, []byte("corrupted copy"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Restore(ctx, m, cp.ID, disk); err == nil {
		t.Fatal("corrupted checkpoint restored")
	}
	requireDisk(t, disk, "original bytes")
	for i := 0; i < 2; i++ {
		if err := s.Delete(m, cp.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(copy); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("checkpoint disk remains: %v", err)
	}
	if list, err := s.List(m); err != nil || len(list) != 0 {
		t.Fatalf("checkpoints = %v, %v", list, err)
	}
}

func TestEncryptedReplicaRestoreAndKeyRotation(t *testing.T) {
	disk, m := testDisk(t, "private payload")
	ctx := context.Background()
	firstKey, secondKey := bytes.Repeat([]byte("a"), 32), bytes.Repeat([]byte("b"), 32)
	primary := &Backups{root: t.TempDir(), replica: t.TempDir(), keys: [][]byte{firstKey}, retention: time.Hour}
	backup, err := primary.Create(ctx, m, disk)
	if err != nil {
		t.Fatal(err)
	}
	if err := primary.Replicate(ctx); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(primary.replica, m.Tenant, m.ID, backup.ID+".arb")
	ciphertext, err := os.ReadFile(archive)
	if err != nil || bytes.Contains(ciphertext, []byte("private payload")) {
		t.Fatalf("replica did not contain an encrypted archive: %v", err)
	}
	destination := &Backups{root: t.TempDir(), replica: primary.replica, keys: [][]byte{secondKey, firstKey}}
	if err := os.WriteFile(disk, []byte("new contents"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := destination.Restore(ctx, m, m.ID, backup.ID, disk); err != nil {
		t.Fatal(err)
	}
	requireDisk(t, disk, "private payload")
	ciphertext[len(ciphertext)-1] ^= 1
	if err := os.WriteFile(archive, ciphertext, 0600); err != nil {
		t.Fatal(err)
	}
	if err := destination.Restore(ctx, m, m.ID, backup.ID, disk); err == nil {
		t.Fatal("corrupted replica restored")
	}
	requireDisk(t, disk, "private payload")
}
