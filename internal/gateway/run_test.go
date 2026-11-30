package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MosetiReagan/runstead/internal/relay"
)

type gatewayTransport func(*http.Request) (*http.Response, error)

func (f gatewayTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGatewaySeparatesCredentialSurfaces(t *testing.T) {
	for _, hosted := range []bool{false, true} {
		calls := 0
		handler := gatewayHTTP(gatewayTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Host != "supervisor" || r.Header.Get("Cookie") != "" {
				t.Fatalf("unexpected upstream route or cookies")
			}
			if hosted && (r.Header.Get(relay.Header) != "fixture-capability" || r.Header.Get("Authorization") != "") {
				t.Fatal("hosted request forwarded the wrong credential types")
			}
			if !hosted && (r.Header.Get(relay.Header) != "" || r.Header.Get("Authorization") != "Bearer fixture") {
				t.Fatal("local request forwarded the wrong credential types")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		}), hosted).Handler
		request := httptest.NewRequest(http.MethodGet, "/v1/machines/local-machine/files?path=fixture", nil)
		request.Header.Set("Cookie", "fixture")
		request.Header.Set("Authorization", "Bearer fixture")
		request.Header.Set(relay.Header, "fixture-capability")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != 200 || calls != 1 {
			t.Fatalf("gateway response = %d, forwarded = %d", recorder.Code, calls)
		}
		if hosted {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/machines", nil))
			if recorder.Code != 404 || recorder.Header().Get("X-Request-ID") == "" || calls != 1 {
				t.Fatalf("gateway admitted a lifecycle request: %d", recorder.Code)
			}
		}
	}
}
