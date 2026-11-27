package execution

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// stream reports incremental output from bounded buffers, with backpressure from
// HTTP writes. Buffers remain capped at 2 MiB per stream; truncation is explicit.
func (g *Guest) stream(w http.ResponseWriter, r *http.Request, id string) {
	g.mu.Lock()
	g.expireJobs(time.Now(), 128)
	j := g.jobs[id]
	g.mu.Unlock()
	if j == nil {
		http.NotFound(w, r)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	encoder := json.NewEncoder(w)
	outPos, errPos := 0, 0
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		j.mu.Lock()
		value := j.value
		out, errOut := j.out, j.errOut
		j.mu.Unlock()
		stdout, stderr := "", ""
		if out == nil && outPos < len(value.Stdout) {
			stdout = value.Stdout[outPos:]
			outPos = len(value.Stdout)
		}
		if out != nil {
			out.mu.Lock()
			text := out.b.String()
			if outPos < len(text) {
				stdout = text[outPos:]
				outPos = len(text)
			}
			out.mu.Unlock()
		}
		if errOut == nil && errPos < len(value.Stderr) {
			stderr = value.Stderr[errPos:]
			errPos = len(value.Stderr)
		}
		if errOut != nil {
			errOut.mu.Lock()
			text := errOut.b.String()
			if errPos < len(text) {
				stderr = text[errPos:]
				errPos = len(text)
			}
			errOut.mu.Unlock()
		}
		if stdout != "" || stderr != "" {
			if encoder.Encode(map[string]any{"type": "output", "stdout": strings.ToValidUTF8(stdout, "�"), "stderr": strings.ToValidUTF8(stderr, "�")}) != nil {
				return
			}
			flusher.Flush()
		}
		if value.State != "RUNNING" {
			encoder.Encode(map[string]any{"type": "exit", "exit_code": value.ExitCode, "state": value.State, "truncated": value.Truncated, "error": value.Error})
			flusher.Flush()
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}
