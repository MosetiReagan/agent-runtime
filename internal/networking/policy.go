// Package networking owns explicit deny-by-default network plans. Applying a
// plan requires operator-enabled runtime configuration and host privileges.
package networking

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"example.org/agent-runtime/internal/security"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Policy struct {
	AllowPublic bool     `json:"allow_public"`
	AllowCIDRs  []string `json:"allow_cidrs"`
	DNS         string   `json:"dns"`
}
type Plan struct {
	MachineID string `json:"machine_id"`
	Namespace string `json:"namespace"`
	HostVeth  string `json:"host_veth"`
	GuestVeth string `json:"guest_veth"`
	Tap       string `json:"tap"`
	Subnet    string `json:"subnet"`
	Gateway   string `json:"gateway"`
	GuestIP   string `json:"guest_ip"`
	Uplink    string `json:"uplink"`
	Policy    Policy `json:"policy"`
}

func Build(id string, slot int, uplink string, p Policy) (Plan, error) {
	if !security.ID(id) || len(id) < 12 || slot < 0 || slot > 16383 || !security.ID(uplink) {
		return Plan{}, errors.New("invalid network allocation")
	}
	if p.DNS != "" {
		addr, e := netip.ParseAddr(p.DNS)
		if e != nil || !addr.Is4() || !addr.IsGlobalUnicast() || addr.IsPrivate() {
			return Plan{}, errors.New("DNS must be approved public IPv4")
		}
	}
	for _, raw := range p.AllowCIDRs {
		prefix, e := netip.ParsePrefix(raw)
		if e != nil || !prefix.Addr().Is4() || !prefix.Addr().IsGlobalUnicast() || prefix.Addr().IsPrivate() || prefix.Bits() < 8 {
			return Plan{}, errors.New("only explicit public IPv4 CIDRs permitted initially")
		}
	}
	a, b := slot/64, (slot%64)*4
	return Plan{MachineID: id, Namespace: "ar-" + id[:12], HostVeth: "ah" + id[:10], GuestVeth: "ag" + id[:10], Tap: "tap0", Subnet: fmt.Sprintf("172.30.%d.%d/30", a, b), Gateway: fmt.Sprintf("172.30.%d.%d", a, b+1), GuestIP: fmt.Sprintf("172.30.%d.%d", a, b+2), Uplink: uplink, Policy: p}, nil
}
func command(ctx context.Context, name string, args ...string) error {
	c := exec.CommandContext(ctx, name, args...)
	out, e := c.CombinedOutput()
	if e != nil {
		return fmt.Errorf("%s: %w: %s", name, e, strings.TrimSpace(string(out)))
	}
	return nil
}
func (p Plan) NamespaceRules() string {
	var allow strings.Builder
	if p.Policy.DNS != "" {
		fmt.Fprintf(&allow, "ip daddr %s udp dport 53 accept\nip daddr %s tcp dport 53 accept\n", p.Policy.DNS, p.Policy.DNS)
	}
	for _, cidr := range p.Policy.AllowCIDRs {
		fmt.Fprintf(&allow, "ip daddr %s accept\n", cidr)
	}
	if p.Policy.AllowPublic {
		allow.WriteString("ip daddr 0.0.0.0/0 accept\n")
	}
	return fmt.Sprintf(`table inet agent_runtime {
 set blocked4 { type ipv4_addr; flags interval; elements = { 0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.0.0.0/24, 192.0.2.0/24, 192.168.0.0/16, 198.18.0.0/15, 198.51.100.0/24, 203.0.113.0/24, 224.0.0.0/3 } }
 chain forward { type filter hook forward priority -20; policy drop;
  ct state invalid drop
  meta nfproto ipv6 drop
  iifname "tap0" ip saddr != %s drop
  oifname "tap0" ct state established,related accept
  iifname "tap0" ip daddr @blocked4 drop
  iifname "tap0" jump egress
 }
 chain egress { %s }
 chain input { type filter hook input priority -20; policy drop; iifname "lo" accept; }
 chain output { type filter hook output priority -20; policy drop; oifname "lo" accept; }
}`, p.GuestIP, allow.String())
}

// Save publishes the owned resource plan before host allocation. The caller must
// serialize slot allocation; the first implementation has no shared IPAM store.
func (p Plan) Save(root string) error {
	if !filepath.IsAbs(root) {
		return errors.New("absolute plan directory required")
	}
	if e := os.MkdirAll(root, 0700); e != nil {
		return e
	}
	data, e := json.MarshalIndent(p, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.OpenFile(filepath.Join(root, p.MachineID+".json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	if _, e = f.Write(data); e != nil {
		return e
	}
	return f.Sync()
}

// Apply does not alter host forwarding/sysctls or create host NAT rules. Those
// global settings must already be explicitly installed by the operator. This
// namespace scaffold is intentionally NOT wired into runtime until routed veth
// addresses, host management CIDRs and NAT ownership have complete validation.
func (p Plan) Apply(ctx context.Context, approved bool) error {
	if !approved {
		return errors.New("operator network approval required")
	}
	steps := [][]string{{"netns", "add", p.Namespace}, {"link", "add", p.HostVeth, "type", "veth", "peer", "name", p.GuestVeth}, {"link", "set", p.GuestVeth, "netns", p.Namespace}, {"netns", "exec", p.Namespace, "ip", "tuntap", "add", "dev", p.Tap, "mode", "tap"}, {"netns", "exec", p.Namespace, "ip", "addr", "add", p.Gateway + "/30", "dev", p.Tap}, {"netns", "exec", p.Namespace, "ip", "link", "set", p.Tap, "up"}, {"netns", "exec", p.Namespace, "ip", "link", "set", "lo", "up"}}
	for _, args := range steps {
		if e := command(ctx, "ip", args...); e != nil {
			return e
		}
	}
	cmd := exec.CommandContext(ctx, "ip", "netns", "exec", p.Namespace, "nft", "-f", "-")
	cmd.Stdin = bytes.NewBufferString(p.NamespaceRules())
	out, e := cmd.CombinedOutput()
	if e != nil {
		return fmt.Errorf("namespace policy: %w: %s", e, out)
	}
	return nil
}
func (p Plan) Cleanup(ctx context.Context, approved bool) error {
	if !approved {
		return errors.New("operator approval required")
	}
	if len(p.MachineID) < 12 || !security.ID(p.MachineID) || p.Namespace != "ar-"+p.MachineID[:12] || p.HostVeth != "ah"+p.MachineID[:10] {
		return errors.New("invalid resource ownership")
	}
	if e := command(ctx, "ip", "netns", "del", p.Namespace); e != nil {
		return e
	}
	return command(ctx, "ip", "link", "del", p.HostVeth)
}
