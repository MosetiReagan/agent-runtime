//go:build linux

package firecracker

import (
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync"
	"syscall"
)

const startupOutputLimit = 16 << 10

var diagnosticSecrets = regexp.MustCompile(`(?i)[a-f0-9]{16,}|(bearer|token|password|secret|credential|authorization)[=: ]+[^\s,;]+`)

// startupOutput keeps a bounded startup tail in host memory. Authenticated
// readiness disables capture before tenant workloads can produce console data.
type startupOutput struct {
	mu    sync.Mutex
	data  []byte
	stage string
	token string
}

func (o *startupOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := len(p)
	if o.stage == "ready" {
		return n, nil
	}
	if len(p) >= startupOutputLimit {
		o.data = append(o.data[:0], p[len(p)-startupOutputLimit:]...)
	} else {
		if extra := len(o.data) + len(p) - startupOutputLimit; extra > 0 {
			o.data = o.data[extra:]
		}
		o.data = append(o.data, p...)
	}
	return n, nil
}

func (o *startupOutput) advance(stage string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.stage = stage
	if stage == "ready" {
		o.data = nil
		o.token = ""
	}
}

func (o *startupOutput) log(id, event string, err error, state *os.ProcessState) {
	o.mu.Lock()
	defer o.mu.Unlock()
	output := string(o.data)
	if o.token != "" {
		output = strings.ReplaceAll(output, o.token, "[REDACTED]")
	}
	output = diagnosticSecrets.ReplaceAllString(output, "[REDACTED]")
	code, signal := -1, ""
	if state != nil {
		code = state.ExitCode()
		if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			signal = status.Signal().String()
		}
	}
	// Host journal only: never append child output to lifecycle errors.
	slog.Info("VMM startup diagnostic", "machine", id, "stage", o.stage, "event", event,
		"exit_code", code, "signal", signal, "error", err, "output", output)
}

type launchedVMM struct {
	done   chan struct{}
	output *startupOutput
}
