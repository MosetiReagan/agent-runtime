package relay

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCapabilityIsBoundAndSingleUse(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	body := []byte("{\"command\":\"pwd\"}")
	path := "/v1/machines/vm-1/exec"
	signed := httptest.NewRequest(http.MethodPost, path, nil)
	capability, err := Sign(key, "tenant-1", "node-1", signed, body, now)
	if err != nil {
		t.Fatal(err)
	}
	auth := &Authorizer{ClusterKey: pub, Node: "node-1"}
	request := func(path, body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Header.Set(Header, capability)
		return r
	}
	if _, err := auth.Authorize(request("/v1/machines/vm-2/exec", string(body)), now); err == nil {
		t.Fatal("accepted another machine")
	}
	if _, err := (&Authorizer{ClusterKey: pub, Node: "node-2"}).Authorize(request(path, string(body)), now); err == nil {
		t.Fatal("accepted another node")
	}
	if _, err := (&Authorizer{ClusterKey: pub, Node: "node-1"}).Authorize(request(path, "{}"), now); err == nil {
		t.Fatal("accepted a changed body")
	}
	if tenant, err := auth.Authorize(request(path, string(body)), now); err != nil || tenant != "tenant-1" {
		t.Fatalf("authorize = %q, %v", tenant, err)
	}
	if _, err := auth.Authorize(request(path, string(body)), now); err == nil {
		t.Fatal("accepted replay")
	}
	if _, err := (&Authorizer{ClusterKey: pub, Node: "node-1"}).Authorize(request(path, string(body)), now.Add(time.Minute)); err == nil {
		t.Fatal("accepted expiry")
	}
}

func TestRelayRejectsLifecycleAndAmbiguousPaths(t *testing.T) {
	for _, path := range []string{"/v1/machines/vm-1/start", "/v1/machines/vm-1/../exec", "/v1/machines/%76m-1/exec",
		"/v1/machines/vm-1/files?path=a&path=b", "/v1/machines/vm-1/backups?source_machine=vm-2"} {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		if id := Machine(r.Method, r.URL); id != "" {
			t.Errorf("%s accepted as %s", path, id)
		}
	}
}
