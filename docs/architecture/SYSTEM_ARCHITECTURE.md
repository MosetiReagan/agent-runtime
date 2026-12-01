# System architecture

The runtime and control plane are early community software. Review the [known limitations](../KNOWN_LIMITATIONS.md) and qualify the exact deployment before relying on it for important workloads.

Self-hosted nodes admit machines against configured local capacity. They run the
API gateway and host agent with file or PostgreSQL metadata. Hosted deployments
add a separate PostgreSQL control plane for organizations, quotas, placement,
and leased jobs. Compute nodes share the same runtime in both deployments.

The API accepts tenant-scoped requests. The supervisor records lifecycle intent
before allocating host resources. It checks the Unix socket peer, caller
authorization, machine ownership, and the requested configuration before acting.
For hosted guest requests the supervisor also verifies a signed capability
specific to the tenant, node, and request. [Security boundaries](../security/SECURITY_BOUNDARIES.md)

The virtualization backend starts, stops, destroys, and recovers guests. The
Firecracker implementation launches through Jailer with dedicated unprivileged
machine identities, private storage, and delegated cgroup v2 limits. Routed
guests use per-machine network namespaces. The guest authenticates its
readiness over vsock before the runtime records `RUNNING`.
[Host/guest protocol](HOST_GUEST_PROTOCOL.md)

Reconciliation compares persisted intent and generation with process identity,
local resource ownership, and guest readiness. Process receipts include the
host boot ID and process start identity. During control-plane outages nodes
continue tracking local state and accept requests with locally configured
tenant credentials. A lost host requires external fencing and a usable encrypted
replica for cold recovery.
[Machine lifecycle](MACHINE_LIFECYCLE.md) · [Hosted control plane](../deployment/CONTROL_PLANE.md)
