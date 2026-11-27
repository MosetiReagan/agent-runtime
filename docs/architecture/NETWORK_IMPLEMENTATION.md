# Network implementation boundary

`internal/networking` now contains validated IPv4 slot plans, resource ownership
metadata, namespace/TAP/veth scaffold creation, and an nftables policy generator.
The policy drops private/link-local/metadata/reserved ranges and IPv6 by default.
Public CIDR allows and approved public DNS are explicit. No network command has
been executed during implementation; no connectivity result is claimed.

This code is intentionally not wired into Firecracker startup: host/namespace
routed veth addresses, namespace forwarding, host management/public-IP blocking,
NAT ownership, robust rollback/IPAM, persisted network reservations and guest
interface/IP configuration remain incomplete. Merely installing this scaffold
would not provide working networking and must not be called isolation acceptance.
Apply is an operator-gated local method, not a remote root-command interface.
Per-machine dedicated netns and actual default-deny guest traffic tests remain
release blockers. The current VMM backend attaches no NIC and therefore no guest
network access is provided. No host firewall/sysctl/routes were changed.
