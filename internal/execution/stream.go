package execution

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

func pendingOutput(buffer *capBuffer, completed string, offset *int) string {
	if buffer == nil {
		return consumeText(completed, offset, true)
	}
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return consumeText(buffer.b.String(), offset, false)
}

func consumeText(text string, offset *int, completed bool) string {
	end := len(text)
	if !completed {
		for i := end - 1; i >= *offset && end-i < utf8.UTFMax; i-- {
			if utf8.RuneStart(text[i]) {
				if !utf8.FullRuneInString(text[i:]) {
					end = i
				}
				break
			}
		}
	}
	pending := strings.ToValidUTF8(text[*offset:end], "�")
	*offset = end
	return pending
}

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
		stdout := pendingOutput(out, value.Stdout, &outPos)
		stderr := pendingOutput(errOut, value.Stderr, &errPos)
		if stdout != "" || stderr != "" {
			if encoder.Encode(map[string]any{"type": "output", "stdout": stdout, "stderr": stderr}) != nil {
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
