package relay

import (
	"crypto/ed25519"
	"encoding/base64"
	"net/http/httptest"
	"testing"
	"time"
)

func FuzzCapabilityDecode(f *testing.F) {
	f.Add([]byte(`{"v":1,"tenant":"tenant","node":"node"}`))
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	f.Fuzz(func(t *testing.T, payload []byte) {
		if len(payload) > 12<<10 {
			t.Skip()
		}
		r := httptest.NewRequest("POST", "/v1/machines/workspace/exec", nil)
		r.Header.Set(Header, base64.RawURLEncoding.EncodeToString(payload)+"."+base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, payload)))
		a := &Authorizer{ClusterKey: key.Public().(ed25519.PublicKey), Node: "node"}
		_, _ = a.Authorize(r, time.Unix(1000, 0))
	})
}
