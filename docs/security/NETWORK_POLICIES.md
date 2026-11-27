# Network policies

The operator controls the routed profile in the local host configuration.
A guest without an attached NIC has only the documented vsock RPC. A guest
with a NIC gets default-deny egress and may use explicitly allowed public IPv4
destinations and one approved DNS resolver. Host services, management addresses,
special-use ranges and other guests are outside the routed profile. Details
and prerequisites are in [routed guest networking](../architecture/NETWORK_IMPLEMENTATION.md).

Real-guest acceptance still requires positive and negative TCP, UDP, DNS and
IPv6 cases covering the host, metadata, private networks and other guests.
