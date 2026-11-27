# Network design

Status: NOT_IMPLEMENTED; no host firewall/routes/interfaces changed.

Plan an owned per-machine network namespace and TAP, a routed namespace boundary,
explicit nftables egress/ingress rules and restricted NAT. Validate addresses,
policy identifiers and tenant allocation before provisioning. Atomic rule updates
and durable ownership manifests must preserve administrator networking. Host
forwarding/firewall installation requires explicit operator approval.

Default deny ingress/egress. Only approved resolver traffic and authorized
outbound destinations may pass. Deny host/management addresses, metadata/link-local,
loopback, unauthorized RFC1918/private ranges, multicast and guest-to-guest traffic.
Implement IPv6 equivalent policy or disable guest IPv6. Domain allowlists alone
are insufficient against DNS rebinding: validate actual resolved destination IPs
and prevent alternate metadata routes. Exposed ports require explicit policy.

Acceptance must originate traffic inside real guests, with positive authorized
controls and negative TCP/UDP/DNS/IPv6/private/metadata/host/cross-guest controls.
Rule installation is not proof. Bandwidth control, policy logs and conntrack cleanup
are absent. Read-only capability inspection is not network feasibility acceptance.
