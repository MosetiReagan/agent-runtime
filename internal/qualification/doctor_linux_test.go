//go:build linux

package qualification

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVirtualizationFlags(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{{"flags : vmx sse", true}, {"flags\t: sse svm", true}, {"model name: vmx", false}, {"flags: notvmx", false}, {"", false}} {
		if got := hasVirtualizationFlag(c.in); got != c.want {
			t.Errorf("%q: got %v", c.in, got)
		}
	}
}
func TestCapabilityParsing(t *testing.T) {
	for _, c := range []struct {
		in   string
		bit  uint
		want bool
	}{{"CapEff:\t0000000000001000", 12, true}, {"CapEff: 0", 12, false}, {"CapEff: invalid", 12, false}, {"", 12, false}, {"CapEff: ffffffffffffffff", 64, false}} {
		if got := hasCapability(c.in, c.bit); got != c.want {
			t.Errorf("%q bit %d: %v", c.in, c.bit, got)
		}
	}
}
func TestField(t *testing.T) {
	if field("A: one\nB: two:three", "B") != "two:three" {
		t.Fatal("field parsing")
	}
	if field("A: one", "missing") != "unknown" {
		t.Fatal("missing field")
	}
}

func TestSystemdVersion(t *testing.T) {
	for _, test := range []struct {
		input string
		want  int
		fail  bool
	}{{"systemd 254 (254.1-1)", 254, false}, {"systemd 255", 255, false}, {"systemd 253", 253, false}, {"unknown", 0, true}} {
		got, err := systemdVersion(test.input)
		if (err != nil) != test.fail || got != test.want {
			t.Fatalf("systemdVersion(%q) = %d, %v", test.input, got, err)
		}
	}
}

func TestIdentityRangeConflict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "passwd")
	if err := os.WriteFile(path, []byte("service:x:2000:2000::/:/bin/false\nworker:x:65545:65545::/:/bin/false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := identityRangeConflict(path, 65536); got == "" {
		t.Fatal("overlapping identity was not detected")
	}
	if got := identityRangeConflict(path, 100000); got != "" {
		t.Fatalf("unexpected collision: %s", got)
	}
}

func TestProbePIDFD(t *testing.T) {
	if result, detail := probePIDFD(); result != "PASS" {
		t.Fatalf("pidfd probe failed in the test runtime: %s %s", result, detail)
	}
}
