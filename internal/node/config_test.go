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

func TestConfigErrorsIdentifyInvalidField(t *testing.T) {
	raw := `{"socket":"/run/rs/api.sock","metadata":"/var/lib/rs","max_cpu":2,"max_memory_mb":256,"api_keys":[{"tenant":"one","sha256":"` + strings.Repeat("a", 64) + `"}]}`
	for _, test := range []struct{ old, new, field string }{
		{`"max_cpu":2`, `"max_cpu":0`, "max_cpu"},
		{`"max_memory_mb":256`, `"max_memory_mb":1`, "max_memory_mb"},
		{"/run/rs/api.sock", "/" + strings.Repeat("x", 107), "socket"},
		{"/var/lib/rs", "relative", "metadata"},
	} {
		_, err := decodeConfig(strings.NewReader(strings.Replace(raw, test.old, test.new, 1)))
		if err == nil || !strings.Contains(err.Error(), test.field) {
			t.Fatalf("%s: %v", test.field, err)
		}
	}
}
