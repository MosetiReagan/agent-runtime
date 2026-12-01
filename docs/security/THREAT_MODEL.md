# Threat model

Runstead executes workloads inside Firecracker microVMs on an operator-managed Linux host. Treat tenants, guest workloads, and guest images as potentially malicious. The host administrator, kernel, supervisor configuration, and configured trust keys are part of the trusted computing base.

| Threat | Relevant controls | Operator responsibility |
| --- | --- | --- |
| Guest escape or host compromise | Firecracker and Jailer, separate VMM identities, seccomp, and cgroup limits | Maintain and qualify the host kernel and VMM; restrict host access and review isolation settings |
| Cross-tenant access | Tenant authorization, machine ownership checks, and scoped credentials | Configure tenant credentials and validate authorization for the deployed API path |
| Network access outside policy | Optional routed networking with per-guest policy | Configure explicit allow/deny rules and test from real guests |
| Resource exhaustion | CPU, memory, PID, disk, admission, and transfer limits | Size host capacity and monitor resource pressure |
| Checkpoint or backup exposure | Ownership checks, content digests, and optional encrypted backups | Protect storage and keys; set retention and test restore procedures |
| Credential disclosure | Short-lived guest credentials, scoped capabilities, and request metadata | Protect configuration, rotate credentials, and keep secrets out of logs |
| Malicious artifact delivery | Digest and signature verification for configured artifacts | Select trusted publishers and protect verification keys |
| Control-plane compromise | Restricted node operations and local authorization checks | Limit service and database access; define recovery and audit retention |

The host administrator remains trusted and can inspect or alter local workloads. No software test or generic profile makes every host configuration secure. Validate the exact kernel, Firecracker/Jailer build, guest image, network policy, and operational controls used in deployment.

See [security boundaries](SECURITY_BOUNDARIES.md), [network policies](NETWORK_POLICIES.md), and [known limitations](../KNOWN_LIMITATIONS.md).
