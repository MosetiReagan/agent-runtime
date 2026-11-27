package controlplane

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBillingSignedDelivery(t *testing.T) {
	key := []byte(strings.Repeat("x", 32))
	const payload = `{"usage":7}`
	const id = "fixture-usage-4"
	var calls atomic.Int64
	var accept atomic.Bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, err := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(id + "\n" + payload))
		expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if err != nil || r.Method != http.MethodPost || string(body) != payload ||
			r.Header.Get("Idempotency-Key") != id || r.Header.Get("X-Runtime-Signature") != expected {
			t.Errorf("invalid signed delivery: %s %v", r.Method, err)
		}
		if accept.Load() {
			w.WriteHeader(204)
		} else {
			w.WriteHeader(503)
		}
	}))
	defer srv.Close()
	endpoint, err := url.Parse(srv.URL + "/v1/runtime-usage")
	if err != nil {
		t.Fatal(err)
	}
	b := Billing{source: "fixture", client: srv.Client(), endpoint: endpoint, key: key}
	change := delivery{ID: 4, Payload: []byte(payload)}
	if err := b.send(context.Background(), change); err == nil {
		t.Fatal("failed delivery accepted")
	}
	accept.Store(true)
	if err := b.send(context.Background(), change); err != nil || calls.Load() != 2 {
		t.Fatalf("delivery = %v, attempts=%d", err, calls.Load())
	}
}
