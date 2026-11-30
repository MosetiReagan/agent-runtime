//go:build linux && amd64

package firecracker

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/MosetiReagan/runstead/internal/artifacts"
)

func TestStartupDiagnosticsBoundedRedactedAndDisabledWhenReady(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(previous)
	token := strings.Repeat("ab", 32)
	o := &startupOutput{stage: "api-readiness", token: token}
	o.Write([]byte(strings.Repeat("x", startupOutputLimit*2)))
	o.Write([]byte("\nstderr token=" + token + " password=private-value"))
	if len(o.data) != startupOutputLimit {
		t.Fatalf("unbounded capture: %d", len(o.data))
	}
	o.log("test-machine", "startup-failed-before-rollback", nil, nil)
	if strings.Contains(log.String(), token) || strings.Contains(log.String(), "private-value") || !strings.Contains(log.String(), "[REDACTED]") {
		t.Fatal("startup credentials were not redacted")
	}
	o.advance("ready")
	o.Write([]byte("tenant-console"))
	if len(o.data) != 0 || o.token != "" {
		t.Fatal("capture retained after readiness")
	}
}

func TestStartupDiagnosticsRetainChildExitAndStderr(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(previous)
	b := &Backend{stateDir: t.TempDir(), bootID: "test-boot",
		manifest: artifacts.Manifest{Artifacts: map[string]artifacts.Artifact{"jailer": {Path: "/bin/sh"}}}}
	child, err := b.launch("owned-exit-test", receipt{UID: 1000, GID: 1000, JailBase: "firecracker"}, "", []string{"-c", "echo jailer-startup-error >&2; exit 42"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-child.done:
	case <-time.After(5 * time.Second):
		t.Fatal("child was not reaped")
	}
	for _, want := range []string{"machine=owned-exit-test", "stage=api-readiness", "exit_code=42", "jailer-startup-error"} {
		if !strings.Contains(log.String(), want) {
			t.Fatalf("missing %q in %s", want, log.String())
		}
	}
}
