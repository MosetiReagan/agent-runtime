package observability

import (
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/MosetiReagan/runstead/pkg/api"
)

type Fleet struct {
	States        map[api.State]int
	CPU           int
	MemoryBytes   int64
	DiskBytes     int64
	RunningMillis int64
}

type Metrics struct {
	mu          sync.Mutex
	requests    uint64
	errors      uint64
	inflight    int64
	seconds     float64
	started     time.Time
	transitions map[api.State]uint64
	Snapshot    func() (Fleet, error)
	Trace       *Trace
}

func New() *Metrics {
	return &Metrics{started: time.Now(), transitions: make(map[api.State]uint64)}
}

func (m *Metrics) Transition(state api.State) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.transitions[state]++
}

type responseStatus struct {
	http.ResponseWriter
	code int
}

func (r *responseStatus) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *responseStatus) WriteHeader(code int) {
	if r.code == 0 {
		r.code = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *responseStatus) Write(data []byte) (int, error) {
	if r.code == 0 {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(data)
}

func (r *responseStatus) Flush() {
	if r.code == 0 {
		r.WriteHeader(http.StatusOK)
	}
	_ = http.NewResponseController(r.ResponseWriter).Flush()
}

func (m *Metrics) Observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		response := &responseStatus{ResponseWriter: w}
		m.mu.Lock()
		m.inflight++
		m.mu.Unlock()
		defer func() {
			m.mu.Lock()
			m.inflight--
			m.requests++
			if response.code >= 400 {
				m.errors++
			}
			m.seconds += time.Since(start).Seconds()
			m.mu.Unlock()
			if m.Trace != nil {
				m.Trace.HTTP(r, response.code, start, time.Now())
			}
		}()
		next.ServeHTTP(response, r)
	})
}

func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	m.mu.Lock()
	requests, errors, inflight, seconds, started := m.requests, m.errors, m.inflight, m.seconds, m.started
	transitions := make(map[api.State]uint64, len(m.transitions))
	for state, value := range m.transitions {
		transitions[state] = value
	}
	m.mu.Unlock()
	fmt.Fprintf(w, "# TYPE agent_runtime_http_requests_total counter\nagent_runtime_http_requests_total %d\n"+
		"# TYPE agent_runtime_http_errors_total counter\nagent_runtime_http_errors_total %d\n"+
		"# TYPE agent_runtime_http_inflight gauge\nagent_runtime_http_inflight %d\n"+
		"# TYPE agent_runtime_http_duration_seconds_total counter\nagent_runtime_http_duration_seconds_total %g\n"+
		"# TYPE agent_runtime_uptime_seconds gauge\nagent_runtime_uptime_seconds %g\n", requests, errors, inflight, seconds, time.Since(started).Seconds())
	fmt.Fprintln(w, "# TYPE agent_runtime_machine_transitions_total counter")
	states := make([]api.State, 0, len(transitions))
	for state := range transitions {
		states = append(states, state)
	}
	slices.Sort(states)
	for _, state := range states {
		fmt.Fprintf(w, "agent_runtime_machine_transitions_total{state=%q} %d\n", state, transitions[state])
	}
	if m.Trace != nil {
		fmt.Fprintf(w, "# TYPE agent_runtime_trace_dropped_total counter\nagent_runtime_trace_dropped_total %d\n", m.Trace.Dropped())
	}
	if m.Snapshot == nil {
		return
	}
	fleet, err := m.Snapshot()
	if err != nil {
		fmt.Fprintln(w, "agent_runtime_fleet_available 0")
		return
	}
	fmt.Fprintln(w, "agent_runtime_fleet_available 1")
	fmt.Fprintln(w, "# TYPE agent_runtime_machines gauge")
	states = []api.State{api.Creating, api.Starting, api.Running, api.Stopping, api.Stopped,
		api.Suspended, api.Failed, api.Recovering, api.Destroying, api.Destroyed}
	for _, state := range states {
		fmt.Fprintf(w, "agent_runtime_machines{state=%q} %d\n", state, fleet.States[state])
	}
	fmt.Fprintf(w, "agent_runtime_reserved_vcpu %d\nagent_runtime_reserved_memory_bytes %d\n"+
		"agent_runtime_reserved_disk_bytes %d\nagent_runtime_machine_running_seconds_total %g\n",
		fleet.CPU, fleet.MemoryBytes, fleet.DiskBytes, float64(fleet.RunningMillis)/1000)
}
