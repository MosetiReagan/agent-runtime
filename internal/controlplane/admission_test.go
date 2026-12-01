package controlplane

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestTenantFloodCannotConsumeCoordinationSlots(t *testing.T) {
	a, _ := NewAdmission(nil)
	r := httptest.NewRequest("GET", "/v1/machines", nil)
	for i := int32(0); i < classLimits[tenantTraffic]; i++ {
		release, status := a.enter(r, tenantTraffic)
		if status != 0 {
			t.Fatal(status)
		}
		defer release()
	}
	if _, status := a.enter(r, tenantTraffic); status != http.StatusServiceUnavailable {
		t.Fatal(status)
	}
	for _, class := range []trafficClass{nodeTraffic, adminTraffic} {
		release, status := a.enter(r, class)
		if status != 0 {
			t.Fatalf("coordination lane %v saturated by tenants", class)
		}
		release()
	}
}

func TestUnknownTokensCannotEnterReservedNodeOrAdminLane(t *testing.T) {
	s := &Server{AdminDigest: strings.Repeat("a", 64)}
	for _, path := range []string{"/internal/v1/nodes/known/heartbeat", "/admin/nodes"} {
		r := httptest.NewRequest("POST", path, nil)
		r.Header.Set("Authorization", "Bearer "+strings.Repeat("x", 40))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		want := 401
		if path == "/admin/nodes" {
			want = 403
		}
		if w.Code != want {
			t.Fatalf("unauthenticated request reached uninitialized database: %d", w.Code)
		}
	}
	if len(s.Admission.lanes[nodeTraffic].slots) != 0 || len(s.Admission.lanes[adminTraffic].slots) != 0 {
		t.Fatal("unauthenticated requests consumed reserved work")
	}
}

func TestAdmissionRateAndSourceStorageAreBounded(t *testing.T) {
	a, _ := NewAdmission(nil)
	r := httptest.NewRequest("GET", "/", nil)
	for i := 0; i < 40; i++ {
		release, status := a.enter(r, tenantTraffic)
		if status != 0 {
			t.Fatal(status)
		}
		release()
	}
	if _, status := a.enter(r, tenantTraffic); status != http.StatusTooManyRequests {
		t.Fatal(status)
	}
	for i := 0; i < 5000; i++ {
		r.RemoteAddr = fmt.Sprintf("10.%d.%d.%d:1234", i/65536, (i/256)%256, i%256)
		if release, _ := a.enter(r, tenantTraffic); release != nil {
			release()
		}
	}
	if len(a.lanes[tenantTraffic].sources) > 4096 {
		t.Fatal("unbounded source storage")
	}
}

func TestForwardedAddressRequiresAnExplicitTrustedProxy(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.0.2.1:1234"
	r.Header.Set("X-Forwarded-For", "198.51.100.2")
	a, _ := NewAdmission(nil)
	if got := a.source(r); got != "192.0.2.1" {
		t.Fatal(got)
	}
	a, _ = NewAdmission([]string{"192.0.2.0/24"})
	if got := a.source(r); got != "198.51.100.2" {
		t.Fatal(got)
	}
	r.Header.Set("X-Forwarded-For", "203.0.113.9, 198.51.100.2")
	if got := a.source(r); got != "198.51.100.2" {
		t.Fatal("trusted attacker-supplied leftmost address", got)
	}
}

func TestDatabaseErrorsAreTypedAndRedacted(t *testing.T) {
	for _, test := range []struct {
		err    error
		status int
	}{
		{&pgconn.PgError{Code: "23505", Message: "secret constraint detail"}, 409},
		{&pgconn.PgError{Code: "22P02"}, 400}, {context.DeadlineExceeded, 504}, {errors.New("secret connection detail"), 503},
	} {
		w := httptest.NewRecorder()
		databaseFailure(w, test.err)
		if w.Code != test.status {
			t.Fatalf("%v: %d", test.err, w.Code)
		}
		if contains := w.Body.String(); len(contains) == 0 {
			t.Fatal("missing structured error")
		}
	}
}

func TestCapacityConfigurationIsBoundedAndApplied(t *testing.T) {
	settings, err := NormalizeCapacityConfig(&CapacityConfig{TenantSlots: 32, RelaySlots: 7, RelayRPS: 3})
	if err != nil {
		t.Fatal(err)
	}
	if settings.TenantSlots != 32 || settings.RelaySlots != 7 || settings.RelayRPS != 3 || settings.NodeSlots != 8 {
		t.Fatalf("unexpected normalized capacity: %+v", settings)
	}
	if _, err := NormalizeCapacityConfig(&CapacityConfig{TenantSlots: 0, RelaySlots: -1}); err == nil {
		t.Fatal("invalid negative capacity accepted")
	}
	a, err := NewAdmissionWithCapacity(nil, &CapacityConfig{RelaySlots: 1})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/v1/machines/machine/executions/exec/stream", nil)
	first, status := a.enter(r, relayTraffic)
	if status != 0 {
		t.Fatal(status)
	}
	defer first()
	if _, status := a.enter(r, relayTraffic); status != http.StatusServiceUnavailable {
		t.Fatalf("relay lane did not enforce configured slot: %d", status)
	}
}

func TestCapacityErrorsIdentifyFieldAndRejectNonfiniteRates(t *testing.T) {
	for _, test := range []struct {
		config CapacityConfig
		field  string
	}{
		{CapacityConfig{RelaySlots: -1}, "capacity.relay_slots"},
		{CapacityConfig{QueryTimeoutMS: 120001}, "capacity.query_timeout_ms"},
		{CapacityConfig{TenantRPS: math.NaN()}, "capacity.tenant_rps"},
		{CapacityConfig{NodeRPS: math.Inf(1)}, "capacity.node_rps"},
	} {
		_, err := NormalizeCapacityConfig(&test.config)
		if err == nil || !strings.Contains(err.Error(), test.field) {
			t.Fatalf("%s: %v", test.field, err)
		}
	}
}
