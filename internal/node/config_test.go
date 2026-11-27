package node

import (
	"fmt"
	"strings"
	"testing"
)

func TestDecodeConfigScopedCredentials(t *testing.T) {
	digest := strings.Repeat("a", 64)
	raw := fmt.Sprintf(`{"socket":"/run/runtime/api.sock","metadata":"/var/lib/runtime",
	  "max_cpu":2,"max_memory_mb":256,"api_keys":[{"tenant":"tenant-one","sha256":%q}]}`, strings.ToUpper(digest))
	cfg, err := decodeConfig(strings.NewReader(raw))
	if err != nil || cfg.Keys[0].SHA256 != digest {
		t.Fatalf("valid config = %#v, %v", cfg, err)
	}
	other := fmt.Sprintf(`,{"tenant":"tenant-two","sha256":%q}`, digest)
	for _, invalid := range []string{
		strings.Replace(raw, "}]}", "}"+other+"]}", 1),
		strings.Replace(raw, "/run/runtime/api.sock", "", 1),
		raw + "{}",
	} {
		if _, err := decodeConfig(strings.NewReader(invalid)); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
}
