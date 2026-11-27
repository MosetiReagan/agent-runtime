//go:build linux

package qualification

import "testing"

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
