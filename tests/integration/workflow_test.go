//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/MosetiReagan/runstead/internal/execution"
	"github.com/MosetiReagan/runstead/internal/machine"
	"github.com/MosetiReagan/runstead/internal/observability"
	rt "github.com/MosetiReagan/runstead/internal/runtime"
	"github.com/MosetiReagan/runstead/internal/server"
	"github.com/MosetiReagan/runstead/internal/storage"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

const fixtureKey = "fixture-only-tenant-key-one-0000000"
const otherKey = "fixture-only-tenant-key-two-0000000"
const fixtureGuestKey = "fixture-only-guest-key-00000000000"

type simulatedGuest struct {
	handler *execution.Guest
	server  *http.Server
	client  *protocol.Client
	done    chan struct{}
}

// This backend is compiled only into the integration test. VM storage and
// virtio-vsock are represented by a directory and a private Unix socket.
type simulatedBackend struct {
	root   string
	mu     sync.Mutex
	guests map[string]*simulatedGuest
}

func (b *simulatedBackend) Start(_ context.Context, m api.Machine) (*protocol.Client, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	workspace := filepath.Join(b.root, m.ID)
	if err := os.MkdirAll(workspace, 0700); err != nil {
		return nil, err
	}
	if m.Template == "failed-create-fixture" {
		if err := os.WriteFile(filepath.Join(workspace, "disk.bin"), []byte("failed guest disk"), 0600); err != nil {
			return nil, err
		}
		return nil, errors.New("fixture provisioning failure")
	}
	handler, err := execution.NewGuest(fixtureGuestKey, workspace, false, nil)
	if err != nil {
		return nil, err
	}
	socket := filepath.Join(workspace, "guest.sock")
	listener, err := server.ListenPrivateUnix(socket)
	if err != nil {
		handler.Close()
		return nil, err
	}
	// Exercise production handlers with a fixed command set and deny the
	// guest-only disk resize and shutdown routes in this test process.
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/shutdown", "/disk/grow":
			http.NotFound(w, r)
			return
		case "/exec":
			body, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
			var req api.ExecRequest
			if readErr != nil || json.Unmarshal(body, &req) != nil || req.WorkingDirectory != "" || len(req.Env) != 0 {
				http.Error(w, "invalid fixture command", http.StatusBadRequest)
				return
			}
			switch req.Command {
			case "printf verified", "printf first; sleep 0.15; printf second", "sleep 30":
			default:
				http.Error(w, "fixture command unavailable", http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		handler.ServeHTTP(w, r)
	})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(listener)
	}()
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	client := &protocol.Client{HTTP: &http.Client{Transport: transport, Timeout: 10 * time.Second}, Token: fixtureGuestKey}
	b.guests[m.ID] = &simulatedGuest{handler: handler, server: srv, client: client, done: done}
	return client, nil
}

func (b *simulatedBackend) Guest(id string) *protocol.Client {
	b.mu.Lock()
	defer b.mu.Unlock()
	if state := b.guests[id]; state != nil {
		return state.client
	}
	return nil
}

func (b *simulatedBackend) Stop(_ context.Context, id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	state := b.guests[id]
	if state == nil {
		return nil
	}
	delete(b.guests, id)
	state.client.HTTP.CloseIdleConnections()
	_ = state.server.Close()
	<-state.done
	return state.handler.Close()
}

func (b *simulatedBackend) Destroy(ctx context.Context, id string) error {
	if err := b.Stop(ctx, id); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(b.root, id))
}

func (b *simulatedBackend) Recover(_ context.Context, id string) (bool, error) {
	return b.Guest(id) != nil, nil
}

func (b *simulatedBackend) DiscardDisk(_ context.Context, id string) error {
	err := os.Remove(filepath.Join(b.root, id, "disk.bin"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (b *simulatedBackend) Close() {
	for id := range b.guests {
		_ = b.Stop(context.Background(), id)
	}
}

func keyDigest(key string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(key))) }

func TestSimulatedDeveloperWorkflow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "runtime-it-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	store, err := machine.Open(filepath.Join(dir, "metadata"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	backend := &simulatedBackend{root: filepath.Join(dir, "guests"), guests: make(map[string]*simulatedGuest)}
	defer backend.Close()
	engine := &rt.Engine{Store: store, Backend: backend, MaxCPU: 4, MaxMemoryMB: 1024, MaxDiskGB: 4}
	keys := []server.Key{{Tenant: "tenant-one", SHA256: keyDigest(fixtureKey)}, {Tenant: "tenant-two", SHA256: keyDigest(otherKey)}}
	metrics := observability.New()
	h := &server.Server{Engine: engine, Keys: keys, Metrics: metrics, Checkpoints: storage.Store{Root: filepath.Join(dir, "snapshots")},
		Disk: func(id string) string { return filepath.Join(backend.root, id, "disk.bin") }}
	socket := filepath.Join(dir, "api.sock")
	listener, err := server.ListenPrivateUnix(socket)
	if err != nil {
		t.Fatal(err)
	}
	apiServer := &http.Server{Handler: metrics.Observe(h), ReadHeaderTimeout: time.Second}
	apiDone := make(chan struct{})
	go func() { defer close(apiDone); _ = apiServer.Serve(listener) }()
	defer func() { _ = apiServer.Close(); <-apiDone }()

	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(dir, "runstead")
	build := exec.CommandContext(ctx, "go", "build", "-o", cli, "./cmd/cli")
	build.Dir = repo
	if result, err := build.CombinedOutput(); err != nil {
		t.Fatalf("CLI fixture build: %v\n%s", err, result)
	}
	workflow := exec.CommandContext(ctx, "python3", "-B", "tests/integration/workflow.py", cli)
	workflow.Dir = repo
	workflow.Env = append(os.Environ(), "PYTHONPATH="+filepath.Join(repo, "sdk/python"),
		"RUNSTEAD_URL=unix://"+socket, "RUNSTEAD_API_KEY="+fixtureKey, "RUNSTEAD_TEST_OTHER_KEY="+otherKey)
	if result, err := workflow.CombinedOutput(); err != nil {
		t.Fatalf("SDK/CLI workflow: %v\n%s", err, result)
	} else {
		t.Logf("%s", result)
	}
	// Compile the actual SDK in a disposable directory and exercise its fetch
	// transport against the same production API over explicit loopback HTTP.
	typescript := filepath.Join(dir, "typescript")
	if err := os.MkdirAll(filepath.Join(typescript, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"package.json", "package-lock.json", "tsconfig.json", "src/index.ts"} {
		data, err := os.ReadFile(filepath.Join(repo, "sdk/typescript", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(typescript, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"ci", "--ignore-scripts", "--no-audit"}, {"run", "build"}} {
		command := exec.CommandContext(ctx, "npm", args...)
		command.Dir = typescript
		if data, err := command.CombinedOutput(); err != nil {
			t.Fatalf("TypeScript fixture build: %v\n%s", err, data)
		}
	}
	tcp := httptest.NewServer(metrics.Observe(h))
	defer tcp.Close()
	tsWorkflow := exec.CommandContext(ctx, "node", "tests/integration/typescript_workflow.mjs")
	tsWorkflow.Dir = repo
	tsWorkflow.Env = append(os.Environ(), "RUNSTEAD_URL="+tcp.URL, "RUNSTEAD_API_KEY="+fixtureKey, "RUNSTEAD_TEST_OTHER_KEY="+otherKey,
		"RUNSTEAD_TS_MODULE="+filepath.Join(typescript, "dist/index.js"))
	if data, err := tsWorkflow.CombinedOutput(); err != nil {
		t.Fatalf("TypeScript workflow: %v\n%s", err, data)
	} else {
		t.Logf("%s", data)
	}
	items, err := store.List(ctx, "tenant-one")
	if err != nil || len(items) != 5 {
		t.Fatalf("metadata = %v, %v", items, err)
	}
	for _, item := range items {
		if item.State != api.Destroyed {
			t.Fatalf("machine %s remains %s", item.ID, item.State)
		}
		if _, err := os.Stat(filepath.Join(backend.root, item.ID)); !os.IsNotExist(err) {
			t.Fatalf("simulated resources remain: %v", err)
		}
	}
}
