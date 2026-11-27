# Security boundaries

The runtime boundaries are experimental. The API gateway runs under a dedicated
unprivileged account and reaches the root supervisor over a protected Unix
socket. Each side checks the peer UID. The supervisor independently checks
tenant credentials and resource ownership. The hosted gateway listener uses TLS
and exposes guest operations authorized by a short-lived capability from the
control plane. [Deployment](../deployment/SELF_HOSTED.md) · [Hosted relay](../deployment/CONTROL_PLANE.md)

The supervisor accepts typed operations and selects the host paths, VMM
identity, limits, and firewall policy from operator configuration. The guest
agent receives commands over authenticated vsock and confines file API
operations to its workspace. Command execution runs inside the guest. Operators
can configure an unprivileged guest workload account. [Host/guest protocol](../architecture/HOST_GUEST_PROTOCOL.md)

Firecracker runs through Jailer using a per-machine UID, GID, storage directory,
and cgroup. Routed guests have a private network namespace and default-deny
egress. Real-host checks for VMM isolation, resource limits, and network
enforcement remain open. [Network policies](NETWORK_POLICIES.md)

The M0 proof attaches to an operator-confirmed dedicated jailed VMM using
trusted staged artifact hashes. A challenge echo measures transport and guest
readiness. The operator owns process cleanup and verifies Jailer enforcement
separately. [Hardware qualification](../deployment/HARDWARE_REQUIREMENTS.md)
