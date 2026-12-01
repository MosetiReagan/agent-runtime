package firecracker

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/MosetiReagan/runstead/internal/networking"
	"github.com/MosetiReagan/runstead/pkg/api"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFirecrackerConfigurationOrder(t *testing.T) {
	b := &Backend{cfg: Config{Root: "/var/lib/runtime", CgroupParent: "test", Network: &networking.Config{EgressKiB: 128}}}
	m := api.Machine{ID: "machine", Resources: api.Resources{CPU: 2, MemoryMB: 256}}
	network := &networking.RoutedPlan{Plan: networking.Plan{Namespace: "test-vm", Tap: "tap-test", GuestMAC: "02:00:00:00:00:02"}}
	args, limits := b.jailerArguments(m, 30001, 30002, network)
	if limits["cpu.max"] != "200000 100000" || limits["memory.max"] != "402653184" ||
		limits["pids.max"] != "128" || !strings.Contains(strings.Join(args, " "), "--netns /run/netns/test-vm") {
		t.Fatalf("jailer args = %v, limits = %v", args, limits)
	}
	var routes []string
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		routes = append(routes, r.URL.Path)
		if r.Method != http.MethodPut || r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("unexpected VMM request %s %v", r.Method, r.Header)
		}
		var data map[string]any
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			t.Fatal(err)
		}
		if r.URL.Path == "/drives/bootstrap" && data["is_read_only"] != true {
			t.Fatalf("bootstrap = %v", data)
		}
		if r.URL.Path == "/network-interfaces/eth0" && (data["host_dev_name"] != "tap-test" || data["tx_rate_limiter"] == nil) {
			t.Fatalf("network = %v", data)
		}
		return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(bytes.NewReader(nil))}, nil
	})}
	if err := b.configureVMM(context.Background(), client, m, network); err != nil {
		t.Fatal(err)
	}
	want := []string{"/machine-config", "/boot-source", "/drives/rootfs", "/drives/bootstrap",
		"/vsock", "/network-interfaces/eth0", "/actions"}
	if !slices.Equal(routes, want) {
		t.Fatalf("routes = %v", routes)
	}
}

func TestFirecrackerRejectsFailedConfigurationBeforeStart(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusBadRequest, Body: http.NoBody}, nil
	})}
	err := (&Backend{}).configureVMM(context.Background(), client, api.Machine{}, nil)
	if err == nil || calls != 1 {
		t.Fatalf("configuration error = %v after %d calls", err, calls)
	}
}

func TestSocketPathsFailBeforeProvisioning(t *testing.T) {
	if err := validateSocketPaths("/var/lib/rs/jails", "firecracker", "01234567890123456789012345678901"); err != nil {
		t.Fatal(err)
	}
	if err := validateSocketPaths("/var/lib/"+strings.Repeat("a", 80), "firecracker", "01234567890123456789012345678901"); err == nil {
		t.Fatal("overlong Unix socket path accepted")
	}
}
