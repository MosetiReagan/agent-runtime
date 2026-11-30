package networking

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"

	"github.com/MosetiReagan/runstead/pkg/api"
)

type PublishConfig struct {
	Address string   `json:"address"`
	First   int      `json:"first_port"`
	Last    int      `json:"last_port"`
	Sources []string `json:"source_cidrs"`
}

type Publishing struct {
	Policy PublishConfig       `json:"policy"`
	Ports  []api.PublishedPort `json:"ports"`
}

func (c PublishConfig) validate() error {
	address, err := netip.ParseAddr(c.Address)
	if err != nil || !address.Is4() || !address.IsGlobalUnicast() || c.First < 1024 ||
		c.Last > 65535 || c.First > c.Last || len(c.Sources) < 1 || len(c.Sources) > 64 {
		return errors.New("invalid uplink port publication policy")
	}
	for _, value := range c.Sources {
		source, err := netip.ParsePrefix(value)
		if err != nil || !source.Addr().Is4() || source != source.Masked() {
			return errors.New("port publication requires explicit IPv4 source prefixes")
		}
	}
	return nil
}

func (p Publishing) validate() error {
	if err := p.Policy.validate(); err != nil {
		return err
	}
	if len(p.Ports) < 1 || len(p.Ports) > 8 {
		return errors.New("invalid number of published ports")
	}
	seen := make(map[string]bool)
	for _, port := range p.Ports {
		key := portKey(port)
		if (port.Protocol != "tcp" && port.Protocol != "udp") || port.HostPort < p.Policy.First ||
			port.HostPort > p.Policy.Last || port.GuestPort < 1 || port.GuestPort > 65535 || seen[key] {
			return errors.New("port request is outside the publication policy")
		}
		seen[key] = true
	}
	return nil
}

func portKey(port api.PublishedPort) string {
	return fmt.Sprintf("%s/%d", port.Protocol, port.HostPort)
}

func (r RoutedPlan) publishIngress() (string, string) {
	var rules, replies strings.Builder
	if r.Publish != nil {
		for _, port := range r.Publish.Ports {
			for _, source := range r.Publish.Policy.Sources {
				fmt.Fprintf(&rules, "iifname %q oifname %q ip saddr %s ip daddr %s %s dport %d ct state new counter accept\n",
					r.Plan.GuestVeth, r.Plan.Tap, source, r.Plan.GuestIP, port.Protocol, port.GuestPort)
				fmt.Fprintf(&replies, "iifname %q oifname %q ip daddr %s %s sport %d ct direction reply ct state established counter accept\n",
					r.Plan.Tap, r.Plan.GuestVeth, source, port.Protocol, port.GuestPort)
			}
		}
	}
	return rules.String(), replies.String()
}

func (r RoutedPlan) publishHost() (translation, ingress, reply string) {
	if r.Publish == nil {
		return "", "", ""
	}
	policy := r.Publish.Policy
	var nat, incoming, outgoing strings.Builder
	nat.WriteString("chain prerouting { type nat hook prerouting priority dstnat; policy accept;\n")
	for _, port := range r.Publish.Ports {
		for _, src := range policy.Sources {
			fmt.Fprintf(&nat, "iifname %q ip daddr %s ip saddr %s %s dport %d counter dnat ip to %s:%d\n",
				r.Plan.Uplink, policy.Address, src, port.Protocol, port.HostPort, r.Plan.GuestIP, port.GuestPort)
			fmt.Fprintf(&incoming, "iifname %q oifname %q ip saddr %s ip daddr %s %s dport %d ct status dnat ct direction original ct original ip daddr %s ct original proto-dst %d counter accept\n",
				r.Plan.Uplink, r.Plan.HostVeth, src, r.Plan.GuestIP, port.Protocol, port.GuestPort, policy.Address, port.HostPort)
			fmt.Fprintf(&outgoing, "iifname %q oifname %q ip daddr %s %s sport %d ct direction reply ct state established,related ct status dnat ct original ip daddr %s ct original proto-dst %d counter accept\n",
				r.Plan.HostVeth, r.Plan.Uplink, src, port.Protocol, port.GuestPort, policy.Address, port.HostPort)
		}
	}
	nat.WriteString("}\n")
	return nat.String(), incoming.String(), outgoing.String()
}

func (m *Manager) publication(ctx context.Context, ports []api.PublishedPort, reserved map[string]bool) (*Publishing, error) {
	if len(ports) == 0 {
		return nil, nil
	}
	if m.config.Publish == nil {
		return nil, errors.New("port publication is disabled")
	}
	p := &Publishing{Policy: *m.config.Publish, Ports: ports}
	if err := p.validate(); err != nil {
		return nil, err
	}
	for _, port := range ports {
		if reserved[p.Policy.Address+"/"+portKey(port)] {
			return nil, errors.New("published host port is already reserved")
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	link, err := net.InterfaceByName(m.config.Uplink)
	if err != nil {
		return nil, err
	}
	addresses, err := link.Addrs()
	if err != nil {
		return nil, err
	}
	for _, candidate := range addresses {
		address, err := netip.ParsePrefix(candidate.String())
		if err == nil && address.Addr().String() == p.Policy.Address {
			return p, nil
		}
	}
	return nil, errors.New("published address is not configured on the approved uplink")
}
