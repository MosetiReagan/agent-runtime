package observability

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Metrics uses fixed label sets; tenant IDs, paths, API keys and commands are not
// metrics labels. Prometheus exposition is dependency-free and access controlled
// by the caller. This is instrumentation, not a benchmark result.
type Metrics struct {
	mu       sync.Mutex
	requests uint64
	errors   uint64
	inflight int64
	seconds  float64
	started  time.Time
}

func New() *Metrics { return &Metrics{started: time.Now()} }
func (m *Metrics) Observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		m.mu.Lock()
		m.inflight++
		m.mu.Unlock()
		defer func() {
			m.mu.Lock()
			m.inflight--
			m.requests++
			m.seconds += time.Since(start).Seconds()
			m.mu.Unlock()
		}()
		next.ServeHTTP(w, r)
	})
}
func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "# TYPE agent_runtime_http_requests_total counter\nagent_runtime_http_requests_total %d\n# TYPE agent_runtime_http_inflight gauge\nagent_runtime_http_inflight %d\n# TYPE agent_runtime_http_duration_seconds_total counter\nagent_runtime_http_duration_seconds_total %g\n# TYPE agent_runtime_uptime_seconds gauge\nagent_runtime_uptime_seconds %g\n", m.requests, m.inflight, m.seconds, time.Since(m.started).Seconds())
}
