package networking

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/MosetiReagan/runstead/pkg/protocol"
)

type Config struct {
	Uplink          string         `json:"uplink"`
	ManagementCIDRs []string       `json:"management_cidrs"`
	Policy          Policy         `json:"policy"`
	Publish         *PublishConfig `json:"publish,omitempty"`
	IngressKiB      int            `json:"ingress_kib_per_second,omitempty"`
	EgressKiB       int            `json:"egress_kib_per_second,omitempty"`
	ReservationRoot string         `json:"reservation_root,omitempty"`
}

type RoutedPlan struct {
	Plan            Plan        `json:"plan"`
	Slot            int         `json:"slot"`
	HostIP          string      `json:"host_ip"`
	NamespaceIP     string      `json:"namespace_ip"`
	TransitSubnet   string      `json:"transit_subnet"`
	ManagementCIDRs []string    `json:"management_cidrs"`
	Table           string      `json:"table"`
	Publish         *Publishing `json:"publish,omitempty"`
}

func BuildRouted(id string, slot int, uplink string, policy Policy, management []string) (RoutedPlan, error) {
	plan, err := Build(id, slot, uplink, policy)
	if err != nil {
		return RoutedPlan{}, err
	}
	if len(management) == 0 || len(management) > 128 {
		return RoutedPlan{}, errors.New("explicit host management IPv4 CIDRs required")
	}
	for _, raw := range management {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil || !prefix.Addr().Is4() || prefix != prefix.Masked() {
			return RoutedPlan{}, errors.New("invalid management CIDR")
		}
	}
	octet, base := slot/64, (slot%64)*4
	digest := sha256.Sum256([]byte(id))
	return RoutedPlan{
		Plan: plan, Slot: slot,
		HostIP:          fmt.Sprintf("172.31.%d.%d", octet, base+1),
		NamespaceIP:     fmt.Sprintf("172.31.%d.%d", octet, base+2),
		TransitSubnet:   fmt.Sprintf("172.31.%d.%d/30", octet, base),
		ManagementCIDRs: management,
		Table:           fmt.Sprintf("ar_%x", digest[:16]),
	}, nil
}

func (r RoutedPlan) Validate() error {
	expected, err := BuildRouted(r.Plan.MachineID, r.Slot, r.Plan.Uplink, r.Plan.Policy, r.ManagementCIDRs)
	if err != nil {
		return err
	}
	if r.Publish != nil {
		if err := r.Publish.validate(); err != nil {
			return err
		}
		expected.Publish = r.Publish
	}
	if !reflect.DeepEqual(expected, r) {
		return errors.New("routed plan ownership or address mismatch")
	}
	return nil
}

func (r RoutedPlan) NamespacePath() string { return filepath.Join("/run/netns", r.Plan.Namespace) }

func (r RoutedPlan) GuestNetwork() *protocol.GuestNetwork {
	return &protocol.GuestNetwork{
		Address: r.Plan.GuestIP + "/30", Gateway: r.Plan.Gateway, MAC: r.Plan.GuestMAC, DNS: r.Plan.Policy.DNS,
	}
}

func (r RoutedPlan) owner() string { return "agent-runtime:" + r.Plan.MachineID }

func (r RoutedPlan) Rules() string {
	translation, ingress, reply := r.publishHost()
	var management strings.Builder
	for _, cidr := range r.ManagementCIDRs {
		fmt.Fprintf(&management, "iifname %q ip daddr %s drop\n", r.Plan.HostVeth, cidr)
	}
	return fmt.Sprintf(`create table inet %[1]s { comment "%[2]s"; }
table inet %[1]s {
 set blocked4 { type ipv4_addr; flags interval; elements = { %[3]s } }
 chain input { type filter hook input priority -30; policy accept; iifname "%[4]s" drop; }
 chain forward { type filter hook forward priority -30; policy accept;
  iifname "%[4]s" meta nfproto ipv6 drop
  iifname "%[4]s" ip saddr != %[5]s drop
  %[10]s
  iifname "%[4]s" ct status dnat drop
  iifname "%[4]s" ip daddr @blocked4 drop
  %[6]s
  iifname "%[4]s" oifname != "%[7]s" drop
  iifname "%[7]s" oifname "%[4]s" ip daddr %[5]s ct state established,related accept
  %[9]s
  oifname "%[4]s" counter drop
 }
 %[8]s
 chain postrouting {
  type nat hook postrouting priority srcnat; policy accept;
  iifname "%[4]s" oifname "%[7]s" ip saddr %[5]s masquerade
 }
}
`, r.Table, r.owner(), blockedIPv4, r.Plan.HostVeth, r.Plan.GuestIP, management.String(), r.Plan.Uplink, translation, ingress, reply)
}

func run(ctx context.Context, input, name string, args ...string) ([]byte, error) {
	path, err := networkTool(name)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C", "LC_ALL=C"}
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		return output, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(output)))
	}
	return output, nil
}

type commandRunner func(context.Context, string, string, ...string) ([]byte, error)

func (r RoutedPlan) apply(ctx context.Context, uid int, run commandRunner) error {
	p := r.Plan
	for _, args := range [][]string{
		{"netns", "add", p.Namespace},
		{"link", "add", "name", p.HostVeth, "address", p.HostMAC, "type", "veth", "peer", "name", p.GuestVeth, "netns", p.Namespace},
		{"-n", p.Namespace, "tuntap", "add", "dev", p.Tap, "mode", "tap", "user", strconv.Itoa(uid)},
		{"-n", p.Namespace, "addr", "add", p.Gateway + "/30", "dev", p.Tap},
		{"-n", p.Namespace, "addr", "add", r.NamespaceIP + "/30", "dev", p.GuestVeth},
		{"addr", "add", r.HostIP + "/30", "dev", p.HostVeth},
	} {
		if _, err := run(ctx, "", "ip", args...); err != nil {
			return err
		}
	}
	// Install both filters before allowing any forwarding through the links.
	ingress, replies := r.publishIngress()
	if _, err := run(ctx, p.namespaceRules(ingress, replies), "ip", "netns", "exec", p.Namespace, "nft", "-f", "-"); err != nil {
		return err
	}
	if _, err := run(ctx, r.Rules(), "nft", "-f", "-"); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"-n", p.Namespace, "link", "set", p.Tap, "up"},
		{"-n", p.Namespace, "link", "set", "lo", "up"},
		{"-n", p.Namespace, "link", "set", p.GuestVeth, "up"},
		{"link", "set", p.HostVeth, "up"},
		{"-n", p.Namespace, "route", "add", "default", "via", r.HostIP, "dev", p.GuestVeth},
		{"netns", "exec", p.Namespace, "sysctl", "-q", "-w", "net.ipv4.ip_forward=1"},
		{"route", "add", p.GuestIP + "/32", "via", r.NamespaceIP, "dev", p.HostVeth},
	} {
		if _, err := run(ctx, "", "ip", args...); err != nil {
			return err
		}
	}
	return nil
}
