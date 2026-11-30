package networking

import (
	"strings"
	"testing"

	"github.com/MosetiReagan/runstead/pkg/api"
)

func TestPortPublicationRulesAreScoped(t *testing.T) {
	r, err := BuildRouted("machine-bc012345", 0, "eth0", Policy{}, []string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	r.Publish = &Publishing{
		Policy: PublishConfig{Address: "192.0.2.25", First: 20000, Last: 20100, Sources: []string{"198.51.100.0/24"}},
		Ports:  []api.PublishedPort{{Protocol: "tcp", HostPort: 20000, GuestPort: 8080}},
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	host := r.Rules()
	for _, required := range []string{"ip daddr 192.0.2.25 ip saddr 198.51.100.0/24 tcp dport 20000",
		"dnat ip to 172.30.0.2:8080", "ct direction reply", "ct original proto-dst 20000"} {
		if !strings.Contains(host, required) {
			t.Errorf("missing scoped publication rule %q", required)
		}
	}
	r.Publish.Ports[0].HostPort = 9000
	if r.Validate() == nil {
		t.Fatal("out-of-range publication accepted")
	}
}
