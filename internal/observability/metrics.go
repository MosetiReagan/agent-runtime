package observability

import (
	"fmt"
	"math"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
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
	requests    atomic.Uint64
	errors      atomic.Uint64
	inflight    atomic.Int64
	secondsBits atomic.Uint64
	durations   [8]atomic.Uint64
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
		m.inflight.Add(1)
		defer func() {
			m.inflight.Add(-1)
			m.requests.Add(1)
			if response.code >= 400 {
				m.errors.Add(1)
			}
			elapsed := time.Since(start).Seconds()
			for i, bound := range [...]float64{.005, .01, .025, .05, .1, .25, 1} {
				if elapsed <= bound {
					m.durations[i].Add(1)
				}
			}
			m.durations[7].Add(1)
			for {
				old := m.secondsBits.Load()
				if m.secondsBits.CompareAndSwap(old, math.Float64bits(math.Float64frombits(old)+elapsed)) {
					break
				}
			}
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
	requests, errors, inflight, seconds, started := m.requests.Load(), m.errors.Load(), m.inflight.Load(), math.Float64frombits(m.secondsBits.Load()), m.started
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
	fmt.Fprintln(w, "# TYPE agent_runtime_http_duration_seconds histogram")
	for i, bound := range [...]string{"0.005", "0.01", "0.025", "0.05", "0.1", "0.25", "1", "+Inf"} {
		fmt.Fprintf(w, "agent_runtime_http_duration_seconds_bucket{le=\"%s\"} %d\n", bound, m.durations[i].Load())
	}
	fmt.Fprintf(w, "agent_runtime_http_duration_seconds_count %d\nagent_runtime_http_duration_seconds_sum %g\n", requests, seconds)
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
