package observability

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOTLPExportResponse(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
		want bool
	}{
		{name: "complete acceptance", code: http.StatusOK, body: `{}`},
		{name: "empty acceptance", code: http.StatusAccepted},
		{name: "rejected spans", code: http.StatusOK,
			body: "{\"partialSuccess\":{\"rejectedSpans\":\"2\",\"errorMessage\":\"queue full\"}}", want: true},
		{name: "numeric rejected spans", code: http.StatusOK,
			body: "{\"partialSuccess\":{\"rejectedSpans\":2}}", want: true},
		{name: "collector error", code: http.StatusOK,
			body: "{\"partialSuccess\":{\"errorMessage\":\"rejected by policy\"}}", want: true},
		{name: "invalid response", code: http.StatusOK, body: `not-json`, want: true},
		{name: "transport error response", code: http.StatusTooManyRequests, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v1/traces" {
					t.Errorf("request = %s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tc.code)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			trace, err := NewTrace(TraceConfig{Endpoint: server.URL, Service: "fixture", Sample: 1000})
			if err != nil {
				t.Fatal(err)
			}
			entry := span{TraceID: "00112233445566778899aabbccddeeff", SpanID: "0011223344556677",
				Name: "GET /v1/health", Start: "1", End: "2"}
			err = trace.send(context.Background(), []span{entry})
			if (err != nil) != tc.want {
				t.Fatalf("send error = %v, want error %v", err, tc.want)
			}
		})
	}
}

func TestOTLPHTTPTraceScrubsPathIdentifiers(t *testing.T) {
	trace, err := NewTrace(TraceConfig{Endpoint: "http://127.0.0.1:4318", Service: "fixture", Sample: 1000})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodGet, "http://runtime/v1/machines/sensitive-id/executions/secret-id/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	trace.HTTP(request, http.StatusOK, start, time.Now())
	select {
	case entry := <-trace.queue:
		if entry.Name != "GET /v1/machines/{id}/executions" {
			t.Fatalf("span name exposes or mislabels the route: %s", entry.Name)
		}
		for _, attribute := range entry.Attributes {
			if attribute.Key == "http.route" && attribute.Value.StringValue != "/v1/machines/{id}/executions" {
				t.Fatalf("route attribute = %s", attribute.Value.StringValue)
			}
		}
	default:
		t.Fatal("trace was not queued")
	}
}
