# Network design

Each routed machine runs Firecracker in a separate network namespace with one
TAP, a routed IPv4 uplink, and explicit nftables policy. A domain lookup alone
cannot grant access to an address. Policy filters actual packet destinations
on the guest boundary, and the host can independently deny its own services
and management ranges. The [implementation](NETWORK_IMPLEMENTATION.md)
describes configuration, ownership and cleanup.

Acceptance must originate traffic inside real guests, with positive authorized
controls and negative TCP, UDP, DNS, IPv6, private-network, metadata, host and
cross-guest controls. Port exposure, bandwidth controls and policy event
collection are separate implementation items.
