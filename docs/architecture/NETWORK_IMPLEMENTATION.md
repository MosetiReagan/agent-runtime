# Routed guest networking

The host agent attaches a network interface only when the operator configures
`backend.network`. The default remains a VM with no network interface. This is
an example section for the host's protected JSON configuration. Replace the
uplink and documentation addresses with values for the deployment.

```json
{
  "uplink": "eth0",
  "management_cidrs": ["192.0.2.10/32"],
  "policy": {
    "dns": "1.1.1.1",
    "allow_cidrs": ["1.1.1.1/32"],
    "allow_public": false
  }
}
```

Use one allocator per host with the current fixed networks. The runtime reserves
a /30 from 172.30.0.0/16 for the guest and a corresponding /30 from
172.31.0.0/16 for the transit link. It skips overlapping host routes. Reserve
the runtime's interface, namespace, and nftables name prefixes for its use.
IPv4 forwarding must already be enabled by the operator. The host needs
`iproute2`, `nftables`, `conntrack`, `sysctl`, and access to `/dev/net/tun`.
For the systemd unit prepare `/run/netns` on the host before service start.
Host firewall policies still apply to forwarding through the selected uplink.

The host records the allocation before creating a netns, TAP and routed veth
pair. Jailer enters the netns. The guest agent configures the interface by MAC
using the read-only bootstrap drive. Include `iproute2` in the trusted guest
image and leave NIC/resolver setup to the guest agent for this profile.

The namespace rejects unsolicited inbound traffic, spoofed IPv4 sources,
IPv6 forwarding, and special-use/private destinations. The host independently
blocks traffic from the guest veth to the host, forbids DNAT and management
destinations, and masquerades permitted traffic on the configured uplink. Scope
approved DNS to a public IPv4 resolver. Port 53 to other resolvers is blocked.
An operator who allows arbitrary public traffic also permits HTTPS to public
services, including services offering DNS over HTTPS.

Stop waits for the tracked VMM to exit. Cleanup validates owned resources and
removes stale connection tracking before releasing the saved address slot.
Forwarding, teardown after interruption, and negative controls still require
testing from a real guest on a qualified host. Port publishing, bandwidth
limits, and policy event collection remain pending.
