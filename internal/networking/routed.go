package networking

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// RoutedPlan separates guest addressing from the point-to-point namespace uplink.
// Operator-owned host policy is never flushed or replaced. Applying this plan is
// an explicit privileged action; generation itself performs no network mutations.
type RoutedPlan struct {
	Plan            Plan     `json:"plan"`
	HostIP          string   `json:"host_ip"`
	NamespaceIP     string   `json:"namespace_ip"`
	ManagementCIDRs []string `json:"management_cidrs"`
	Table           string   `json:"table"`
}

func BuildRouted(id string, slot int, uplink string, p Policy, management []string) (RoutedPlan, error) {
	base, e := Build(id, slot, uplink, p)
	if e != nil {
		return RoutedPlan{}, e
	}
	if len(management) == 0 {
		return RoutedPlan{}, errors.New("explicit host management CIDRs required")
	}
	for _, raw := range management {
		prefix, e := netip.ParsePrefix(raw)
		if e != nil || !prefix.Addr().Is4() {
			return RoutedPlan{}, errors.New("invalid management CIDR")
		}
	}
	a, b := slot/64, (slot%64)*4
	return RoutedPlan{Plan: base, HostIP: fmt.Sprintf("172.31.%d.%d", a, b+1), NamespaceIP: fmt.Sprintf("172.31.%d.%d", a, b+2), ManagementCIDRs: management, Table: "ar_" + id[:12]}, nil
}
func (r RoutedPlan) Validate() error {
	if len(r.Plan.MachineID) < 12 {
		return errors.New("invalid machine ID")
	}
	expected, e := BuildRouted(r.Plan.MachineID, slotFromIP(r.Plan.GuestIP), r.Plan.Uplink, r.Plan.Policy, r.ManagementCIDRs)
	if e != nil {
		return e
	}
	a, _ := json.Marshal(expected)
	b, _ := json.Marshal(r)
	if !bytes.Equal(a, b) {
		return errors.New("routed plan ownership/address mismatch")
	}
	return nil
}
func slotFromIP(ip string) int {
	a, e := netip.ParseAddr(ip)
	if e != nil || !a.Is4() {
		return -1
	}
	b := a.As4()
	if b[0] != 172 || b[1] != 30 || b[3]%4 != 2 {
		return -1
	}
	return int(b[2])*64 + int(b[3])/4
}
func (r RoutedPlan) Rules() string {
	var management strings.Builder
	for _, cidr := range r.ManagementCIDRs {
		fmt.Fprintf(&management, "iifname \"%s\" ip daddr %s drop\n", r.Plan.HostVeth, cidr)
	}
	return fmt.Sprintf(`table inet %s {
 chain input { type filter hook input priority -30; policy accept; iifname "%s" drop; }
 chain forward { type filter hook forward priority -30; policy accept;
  iifname "%s" meta nfproto ipv6 drop
  iifname "%s" ip saddr != %s drop
  %s
  iifname "%s" oifname != "%s" drop
  oifname "%s" ct state established,related accept
  oifname "%s" drop
 }
}
table ip %s {
 chain postrouting { type nat hook postrouting priority srcnat; policy accept; ip saddr %s/32 oifname "%s" masquerade; }
}
`, r.Table, r.Plan.HostVeth, r.Plan.HostVeth, r.Plan.HostVeth, r.Plan.GuestIP, management.String(), r.Plan.HostVeth, r.Plan.Uplink, r.Plan.HostVeth, r.Plan.HostVeth, r.Table, r.Plan.GuestIP, r.Plan.Uplink)
}
func nft(ctx context.Context, namespace, input string) error {
	var cmd *exec.Cmd
	if namespace == "" {
		cmd = exec.CommandContext(ctx, "nft", "-f", "-")
	} else {
		cmd = exec.CommandContext(ctx, "ip", "netns", "exec", namespace, "nft", "-f", "-")
	}
	cmd.Stdin = strings.NewReader(input)
	out, e := cmd.CombinedOutput()
	if e != nil {
		return fmt.Errorf("nft transaction: %w: %s", e, out)
	}
	return nil
}
func (r RoutedPlan) Apply(ctx context.Context, approved bool) error {
	if !approved {
		return errors.New("operator networking approval required")
	}
	if e := r.Validate(); e != nil {
		return e
	}
	forward, e := os.ReadFile("/proc/sys/net/ipv4/ip_forward")
	if e != nil || strings.TrimSpace(string(forward)) != "1" {
		return errors.New("host IPv4 forwarding must already be operator-enabled")
	}
	if e = r.Plan.Apply(ctx, true); e != nil {
		return e
	}
	commands := [][]string{{"addr", "add", r.HostIP + "/30", "dev", r.Plan.HostVeth}, {"link", "set", r.Plan.HostVeth, "up"}, {"netns", "exec", r.Plan.Namespace, "ip", "addr", "add", r.NamespaceIP + "/30", "dev", r.Plan.GuestVeth}, {"netns", "exec", r.Plan.Namespace, "ip", "link", "set", r.Plan.GuestVeth, "up"}, {"netns", "exec", r.Plan.Namespace, "ip", "route", "add", "default", "via", r.HostIP}, {"netns", "exec", r.Plan.Namespace, "sysctl", "-q", "-w", "net.ipv4.ip_forward=1"}, {"route", "add", r.Plan.GuestIP + "/32", "via", r.NamespaceIP, "dev", r.Plan.HostVeth}}
	for _, args := range commands {
		if e = command(ctx, "ip", args...); e != nil {
			return e
		}
	}
	return nft(ctx, "", r.Rules())
}
func (r RoutedPlan) Cleanup(ctx context.Context, approved bool) error {
	if !approved {
		return errors.New("operator approval required")
	}
	if e := r.Validate(); e != nil {
		return e
	}
	var failures []string
	for _, args := range [][]string{{"delete", "table", "inet", r.Table}, {"delete", "table", "ip", r.Table}} {
		if e := command(ctx, "nft", args...); e != nil {
			failures = append(failures, e.Error())
		}
	}
	if e := command(ctx, "ip", "route", "del", r.Plan.GuestIP+"/32", "via", r.NamespaceIP, "dev", r.Plan.HostVeth); e != nil {
		failures = append(failures, e.Error())
	}
	if e := command(ctx, "ip", "netns", "del", r.Plan.Namespace); e != nil {
		failures = append(failures, e.Error())
	}
	if e := command(ctx, "ip", "link", "del", r.Plan.HostVeth); e != nil {
		failures = append(failures, e.Error())
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}

// Allocator serializes same-process reservations with O_EXCL across processes.
// Stale reservations are retained for explicit reconciliation, never reused blindly.
func Reserve(root, id, uplink string, p Policy, management []string) (RoutedPlan, error) {
	if !filepath.IsAbs(root) {
		return RoutedPlan{}, errors.New("absolute reservation root required")
	}
	if e := os.MkdirAll(root, 0700); e != nil {
		return RoutedPlan{}, e
	}
	for slot := 0; slot < 16384; slot++ {
		plan, e := BuildRouted(id, slot, uplink, p, management)
		if e != nil {
			return RoutedPlan{}, e
		}
		path := filepath.Join(root, fmt.Sprintf("slot-%05d.json", slot))
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if os.IsExist(e) {
			continue
		}
		if e != nil {
			return RoutedPlan{}, e
		}
		data, _ := json.Marshal(plan)
		_, e = f.Write(data)
		if e == nil {
			e = f.Sync()
		}
		f.Close()
		if e != nil {
			return RoutedPlan{}, e
		}
		return plan, nil
	}
	return RoutedPlan{}, errors.New("network address pool exhausted")
}

var _ = time.Second
