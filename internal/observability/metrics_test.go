package observability

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MosetiReagan/runstead/pkg/api"
)

func TestMetricsObserveHTTPAndFleet(t *testing.T) {
	metrics := New()
	metrics.Snapshot = func() (Fleet, error) {
		return Fleet{States: map[api.State]int{api.Running: 1}, CPU: 2, MemoryBytes: 256 << 20, RunningMillis: 1250}, nil
	}
	metrics.Transition(api.Running)
	handler := metrics.Observe(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/machines", nil))
	out := httptest.NewRecorder()
	metrics.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, line := range []string{
		"agent_runtime_http_requests_total 1",
		"agent_runtime_http_errors_total 1",
		"agent_runtime_http_inflight 0",
		"agent_runtime_machines{state=\"RUNNING\"} 1",
		"agent_runtime_reserved_vcpu 2",
		"agent_runtime_machine_running_seconds_total 1.25",
	} {
		if !strings.Contains(out.Body.String(), line+"\n") {
			t.Errorf("missing metric %q", line)
		}
	}
}

func BenchmarkObserveParallel(b *testing.B) {
	metrics := New()
	handler := metrics.Observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		r := httptest.NewRequest("GET", "/v1/health", nil)
		for pb.Next() {
			handler.ServeHTTP(httptest.NewRecorder(), r)
		}
	})
}
