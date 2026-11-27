# System architecture

Status: EXPERIMENTAL design. Only qualification CLI/probes exist; the following
runtime/control-plane boundaries are not implemented.

Community: local authenticated API/scheduler + PostgreSQL + compute host agent.
Hosted: separate organization/allocation control plane talking to the same node
runtime. No Redis dependency until a concrete need is demonstrated. No database
schema/driver has been chosen; an in-memory store will not stand in for durability.

The API accepts tenant-scoped intents and persists them before allocating host
resources. A narrow typed Unix-socket interface reaches the privileged host
boundary. Validate identifiers/resources/image/policy references; no arbitrary
root commands, host paths, Firecracker flags, UIDs or nftables statements from
remote users. Socket ownership, peer credentials and authentication are required.

A future VirtualizationBackend owns Prepare/Start/Stop/Destroy/Inspect and VMM
failure events. Implement FirecrackerBackend only after M0; do not create unused
alternative backends. It launches a pinned matching Firecracker/Jailer pair with
seccomp, dedicated unprivileged machine identities, private storage, namespaces
and delegated cgroup v2 limits. The guest must authenticate per-boot readiness
before the runtime records RUNNING. The M0 echo diagnostic is not that protocol.

Reconciliation compares persisted intent/generation with real process identity,
storage/network ownership and observed readiness. PID alone is insufficient;
bind host boot ID/process start identity and leases. Persist cleanup manifests to
recover partial provisioning. Temporary control-plane loss preserves authorized
execution while refusing unauthenticated allocation. Design host-local failure
handling independently of the commercial cloud.

No dashboard, remote privileged API, daemon, guest command agent or hosted
service is present. Threat mitigations remain requirements until tested.
