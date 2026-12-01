package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadConfigActionableErrors(t *testing.T) {
	valid := `{"socket":"/run/runstead/api.sock","postgres_service":"fixture","admin_sha256":"` + strings.Repeat("a", 64) + `"}`
	for _, test := range []struct{ old, replacement, field string }{
		{"fixture", "bad service", "postgres_service"},
		{strings.Repeat("a", 64), "invalid", "admin_sha256"},
		{"/run/runstead/api.sock", "/" + strings.Repeat("x", 107), "socket"},
	} {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(strings.Replace(valid, test.old, test.replacement, 1)), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := readConfig(path)
		if err == nil || !strings.Contains(err.Error(), test.field) {
			t.Fatalf("%s: %v", test.field, err)
		}
	}
}
