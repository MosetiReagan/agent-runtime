package networking

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	"github.com/MosetiReagan/runstead/internal/security"
)

const slotCount = 16384

const blockedIPv4 = "0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.0.0.0/24, 192.0.2.0/24, 192.88.99.0/24, 192.168.0.0/16, 198.18.0.0/15, 198.51.100.0/24, 203.0.113.0/24, 224.0.0.0/3"

var interfaceName = regexp.MustCompile("^[A-Za-z0-9_.-]{1,15}$")

type Policy struct {
	AllowPublic bool     `json:"allow_public"`
	AllowCIDRs  []string `json:"allow_cidrs"`
	AuditDrops  bool     `json:"audit_drops,omitempty"`
	DNS         string   `json:"dns"`
}

type Plan struct {
	MachineID string `json:"machine_id"`
	Namespace string `json:"namespace"`
	HostVeth  string `json:"host_veth"`
	HostMAC   string `json:"host_mac"`
	GuestVeth string `json:"guest_veth"`
	GuestMAC  string `json:"guest_mac"`
	Tap       string `json:"tap"`
	Subnet    string `json:"subnet"`
	Gateway   string `json:"gateway"`
	GuestIP   string `json:"guest_ip"`
	Uplink    string `json:"uplink"`
	Policy    Policy `json:"policy"`
}

func Build(id string, slot int, uplink string, policy Policy) (Plan, error) {
	if !security.ID(id) || len(id) < 12 || slot < 0 || slot >= slotCount || !interfaceName.MatchString(uplink) || uplink == "." || uplink == ".." {
		return Plan{}, errors.New("invalid network allocation")
	}
	if policy.DNS != "" {
		addr, err := netip.ParseAddr(policy.DNS)
		if err != nil || !addr.Is4() || !addr.IsGlobalUnicast() || addr.IsPrivate() {
			return Plan{}, errors.New("DNS requires an approved public IPv4 address")
		}
		for _, raw := range strings.Split(blockedIPv4, ", ") {
			if netip.MustParsePrefix(raw).Contains(addr) {
				return Plan{}, errors.New("DNS address belongs to a blocked network")
			}
		}
	}
	if len(policy.AllowCIDRs) > 128 {
		return Plan{}, errors.New("too many IPv4 egress prefixes")
	}
	for _, raw := range policy.AllowCIDRs {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil || !prefix.Addr().Is4() || !prefix.Addr().IsGlobalUnicast() ||
			prefix.Addr().IsPrivate() || prefix != prefix.Masked() || prefix.Bits() < 8 {
			return Plan{}, errors.New("egress prefixes must be canonical public IPv4 CIDRs")
		}
	}
	digest := sha256.Sum256([]byte(id))
	octet, base := slot/64, (slot%64)*4
	return Plan{
		MachineID: id,
		Namespace: "ar-" + id,
		HostVeth:  fmt.Sprintf("arh%x", digest[:6]),
		HostMAC:   fmt.Sprintf("02:%02x:%02x:%02x:%02x:%02x", digest[6], digest[7], digest[8], digest[9], digest[10]),
		GuestVeth: "uplink0",
		GuestMAC:  fmt.Sprintf("06:%02x:%02x:%02x:%02x:%02x", digest[11], digest[12], digest[13], digest[14], digest[15]),
		Tap:       "tap0",
		Subnet:    fmt.Sprintf("172.30.%d.%d/30", octet, base),
		Gateway:   fmt.Sprintf("172.30.%d.%d", octet, base+1),
		GuestIP:   fmt.Sprintf("172.30.%d.%d", octet, base+2),
		Uplink:    uplink,
		Policy:    policy,
	}, nil
}

func (p Plan) NamespaceRules() string { return p.namespaceRules("", "") }

func (p Plan) namespaceRules(ingress, replies string) string {
	var allow strings.Builder
	if p.Policy.DNS != "" {
		fmt.Fprintf(&allow, "ip daddr %s udp dport 53 accept\nip daddr %s tcp dport 53 accept\n", p.Policy.DNS, p.Policy.DNS)
	}
	allow.WriteString("udp dport 53 drop\ntcp dport 53 drop\n")
	for _, cidr := range p.Policy.AllowCIDRs {
		fmt.Fprintf(&allow, "ip daddr %s accept\n", cidr)
	}
	if p.Policy.AllowPublic {
		allow.WriteString("meta nfproto ipv4 accept\n")
	}
	audit := ""
	if p.Policy.AuditDrops {
		audit = fmt.Sprintf("limit rate 5/second burst 10 packets log prefix %q", fmt.Sprintf("runtime namespace %.12s ", p.MachineID))
	}
	return fmt.Sprintf(`table inet agent_runtime {
 set blocked4 { type ipv4_addr; flags interval; elements = { %s } }
 chain forward { type filter hook forward priority -20; policy drop;
  ct state invalid drop
  meta nfproto ipv6 drop
  iifname "%s" ip saddr != %s drop
  iifname "%s" oifname "%s" ip daddr %s ct state established,related accept
  %s
  %s
  iifname "%s" oifname "%s" ip daddr @blocked4 counter drop
  iifname "%s" oifname "%s" jump egress
  %s
  counter drop
 }
 chain egress { %s }
 chain input { type filter hook input priority -20; policy drop; iifname "lo" accept; }
 chain output { type filter hook output priority -20; policy drop; oifname "lo" accept; }
}
`, blockedIPv4, p.Tap, p.GuestIP, p.GuestVeth, p.Tap, p.GuestIP,
		ingress, replies, p.Tap, p.GuestVeth, p.Tap, p.GuestVeth, audit, allow.String())
}
