package networking

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestRoutedPlanFiltersBeforeForwarding(t *testing.T) {
	plan, err := BuildRouted("fixture-machine", 42, "eth0", Policy{
		DNS: "1.1.1.1", AllowCIDRs: []string{"1.1.1.0/24"},
	}, []string{"8.8.8.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Validate(); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("fixture firewall installation rejected")
	filters, links := 0, 0
	run := func(_ context.Context, input, name string, args ...string) ([]byte, error) {
		if input != "" {
			filters++
			if !strings.Contains(input, "169.254.0.0/16") || !strings.Contains(input, plan.Plan.GuestIP) {
				t.Fatalf("missing guest or protected address constraints in %s rules", name)
			}
			if filters == 2 {
				return nil, failure
			}
		}
		if strings.Contains(strings.Join(args, " "), "link set") {
			links++
		}
		return nil, nil
	}
	if err := plan.apply(context.Background(), 200001, run); !errors.Is(err, failure) || filters != 2 || links != 0 {
		t.Fatalf("apply = %v, rule loads=%d, enabled links=%d", err, filters, links)
	}
}

func TestNetworkInputValidation(t *testing.T) {
	for _, p := range []Policy{{DNS: "169.254.169.254"}, {DNS: "::1"}, {AllowCIDRs: []string{"2001:db8::/32"}}} {
		if _, err := BuildRouted("fixture-machine", 0, "eth0", p, nil); err == nil {
			t.Fatalf("approved invalid policy: %+v", p)
		}
	}
}
