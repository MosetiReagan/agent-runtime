//go:build linux && amd64

package firecracker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MosetiReagan/runstead/internal/artifacts"
	"github.com/MosetiReagan/runstead/internal/networking"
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

func TestStopRemovesJailerPIDFileBeforePersistentRelaunch(t *testing.T) {
	for _, binary := range []string{"firecracker", "firecracker-v1.18.0"} {
		t.Run(binary, func(t *testing.T) {
			root := t.TempDir()
			network, err := networking.NewManager(filepath.Join(root, "network"), nil)
			if err != nil {
				t.Fatal(err)
			}
			b := &Backend{cfg: Config{Root: root}, stateDir: root, network: network}
			id := strings.Repeat("a", 32)
			r := receipt{UID: 1000, GID: 1000, JailBase: binary}
			if err := b.saveReceipt(id, r); err != nil {
				t.Fatal(err)
			}
			jail := b.jailAt(id, binary)
			if err := os.MkdirAll(jail, 0700); err != nil {
				t.Fatal(err)
			}
			// A stale PID file must not be used to signal an unrelated process.
			for _, name := range []string{binary + ".pid", "rootfs.ext4", "kernel"} {
				if err := os.WriteFile(filepath.Join(jail, name), []byte("preserve-or-clean"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			for attempt := 0; attempt < 2; attempt++ {
				if err := b.stopLocked(context.Background(), id); err != nil {
					t.Fatal(err)
				}
				pidfile := filepath.Join(jail, binary+".pid")
				file, err := os.OpenFile(pidfile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if err != nil {
					t.Fatalf("Jailer exclusive PID-file creation on launch %d: %v", attempt+2, err)
				}
				file.Close()
			}
			for _, name := range []string{"rootfs.ext4", "kernel"} {
				data, err := os.ReadFile(filepath.Join(jail, name))
				if err != nil || string(data) != "preserve-or-clean" {
					t.Fatalf("persistent %s changed: %v", name, err)
				}
			}
		})
	}
}
