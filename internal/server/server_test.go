package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MosetiReagan/runstead/internal/machine"
	rt "github.com/MosetiReagan/runstead/internal/runtime"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

const (
	tenantOneKey = "unit-test-tenant-one-token-000000000000"
	tenantTwoKey = "unit-test-tenant-two-token-000000000000"
)

func newTestServer(t *testing.T) (*Server, *machine.Store) {
	t.Helper()
	store, err := machine.Open(filepath.Join(t.TempDir(), "metadata"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h := &Server{
		Engine: &rt.Engine{Store: store},
		Keys: []Key{
			{Tenant: "tenant-one", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(tenantOneKey)))},
			{Tenant: "tenant-two", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(tenantTwoKey)))},
		},
	}
	return h, store
}

func serve(h http.Handler, method, target, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func decodeError(t *testing.T, w *httptest.ResponseRecorder) api.Error {
	t.Helper()
	var got api.Error
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode error response: %v; body=%q", err, w.Body.String())
	}
	if got.RequestID == "" || got.RequestID != w.Header().Get("X-Request-ID") {
		t.Fatalf("error request ID %q does not match response header %q", got.RequestID, w.Header().Get("X-Request-ID"))
	}
	return got
}

func TestHealthAndAuthenticationErrors(t *testing.T) {
	h, _ := newTestServer(t)

	health := serve(h, http.MethodGet, "/v1/health", "", "")
	if health.Code != http.StatusOK || health.Header().Get("X-Request-ID") == "" {
		t.Fatalf("health response: status=%d request_id=%q body=%s", health.Code, health.Header().Get("X-Request-ID"), health.Body.String())
	}

	denied := serve(h, http.MethodGet, "/v1/machines", "", "")
	if denied.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated machine list status = %d, want 401", denied.Code)
	}
	if got := decodeError(t, denied); got.Code != "UNAUTHORIZED" {
		t.Fatalf("unauthenticated machine list code = %q, want UNAUTHORIZED", got.Code)
	}

	wrongMethod := serve(h, http.MethodPost, "/v1/health", "", "")
	if wrongMethod.Code != http.StatusMethodNotAllowed || wrongMethod.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("health method response: status=%d Allow=%q", wrongMethod.Code, wrongMethod.Header().Get("Allow"))
	}
}

func TestMachineListPaginationAndTenantIsolation(t *testing.T) {
	h, store := newTestServer(t)
	now := time.Now().UTC()
	for _, m := range []api.Machine{
		{ID: "machine-a", Tenant: "tenant-one", Template: "base", State: api.Stopped, CreatedAt: now, UpdatedAt: now, IdempotencyKey: "private-idempotency", RequestDigest: "private-digest"},
		{ID: "machine-b", Tenant: "tenant-one", Template: "base", State: api.Stopped, CreatedAt: now, UpdatedAt: now},
		{ID: "machine-c", Tenant: "tenant-one", Template: "base", State: api.Stopped, CreatedAt: now, UpdatedAt: now},
		{ID: "machine-z", Tenant: "tenant-two", Template: "base", State: api.Stopped, CreatedAt: now, UpdatedAt: now},
	} {
		if err := store.Save(t.Context(), m); err != nil {
			t.Fatal(err)
		}
	}

	first := serve(h, http.MethodGet, "/v1/machines?limit=1", tenantOneKey, "")
	if first.Code != http.StatusOK {
		t.Fatalf("first page status = %d: %s", first.Code, first.Body.String())
	}
	var firstPage struct {
		Machines   []api.Machine `json:"machines"`
		NextCursor string        `json:"next_cursor"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &firstPage); err != nil {
		t.Fatal(err)
	}
	if len(firstPage.Machines) != 1 || firstPage.Machines[0].ID != "machine-a" || firstPage.NextCursor != "machine-a" {
		t.Fatalf("unexpected first page: %+v", firstPage)
	}
	if firstPage.Machines[0].IdempotencyKey != "" || firstPage.Machines[0].RequestDigest != "" {
		t.Fatalf("list leaked private machine fields: %+v", firstPage.Machines[0])
	}

	second := serve(h, http.MethodGet, "/v1/machines?limit=1&after="+firstPage.NextCursor, tenantOneKey, "")
	var secondPage struct {
		Machines   []api.Machine `json:"machines"`
		NextCursor string        `json:"next_cursor"`
	}
	if second.Code != http.StatusOK || json.Unmarshal(second.Body.Bytes(), &secondPage) != nil {
		t.Fatalf("second page response: status=%d body=%s", second.Code, second.Body.String())
	}
	if len(secondPage.Machines) != 1 || secondPage.Machines[0].ID != "machine-b" || secondPage.NextCursor != "machine-b" {
		t.Fatalf("unexpected second page: %+v", secondPage)
	}

	otherTenantList := serve(h, http.MethodGet, "/v1/machines", tenantTwoKey, "")
	var otherPage struct {
		Machines []api.Machine `json:"machines"`
	}
	if otherTenantList.Code != http.StatusOK || json.Unmarshal(otherTenantList.Body.Bytes(), &otherPage) != nil {
		t.Fatalf("other tenant list: status=%d body=%s", otherTenantList.Code, otherTenantList.Body.String())
	}
	if len(otherPage.Machines) != 1 || otherPage.Machines[0].ID != "machine-z" {
		t.Fatalf("tenant list leaked or omitted machines: %+v", otherPage.Machines)
	}

	foreignMachine := serve(h, http.MethodGet, "/v1/machines/machine-z", tenantOneKey, "")
	if foreignMachine.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant machine lookup status = %d, want 404", foreignMachine.Code)
	}
	if got := decodeError(t, foreignMachine); got.Code != "NOT_FOUND" {
		t.Fatalf("cross-tenant lookup code = %q, want NOT_FOUND", got.Code)
	}
}

func TestMachineListRejectsInvalidPagination(t *testing.T) {
	h, _ := newTestServer(t)
	for _, target := range []string{
		"/v1/machines?limit=0",
		"/v1/machines?limit=1&limit=2",
		"/v1/machines?unexpected=value",
		"/v1/machines?after=../../etc/passwd",
	} {
		w := serve(h, http.MethodGet, target, tenantOneKey, "")
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", target, w.Code)
			continue
		}
		if got := decodeError(t, w); got.Code != "INVALID_PAGINATION" {
			t.Errorf("%s code = %q, want INVALID_PAGINATION", target, got.Code)
		}
	}
}

func TestCreateRejectsOversizedAndUnknownRequestFields(t *testing.T) {
	h, _ := newTestServer(t)
	cases := []struct {
		name string
		body string
	}{
		{name: "body limit", body: strings.Repeat("x", protocol.MaxBody+1)},
		{name: "unknown field", body: `{"template":"base","resources":{"cpu":1,"memory_mb":128,"disk_gb":1},"privileged":true}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := serve(h, http.MethodPost, "/v1/machines", tenantOneKey, tc.body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", w.Code, w.Body.String())
			}
			if got := decodeError(t, w); got.Code != "INVALID_REQUEST" {
				t.Fatalf("error code = %q, want INVALID_REQUEST", got.Code)
			}
		})
	}
}
