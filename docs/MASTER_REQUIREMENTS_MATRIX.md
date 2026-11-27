# Master requirements matrix

| Area | Source coverage | Remaining qualification or scope |
|---|---|---|
| Host qualification | KVM and host probes, observed Firecracker release lock and advisory review | Independently qualified guest boot and enforcement |
| Runtime lifecycle | Per-machine concurrency, idempotent operation journal, live-process adoption, stopped-disk recovery and cleanup | Legacy unjournaled jails require operator reconciliation |
| Firecracker and guest agent | Jailer, cgroup checks, signed image pins, expiring vsock tokens, optional UID/GID drop and bounded execution history | Real jail, guest clock, socket and shutdown qualification |
| Persistence | File and PostgreSQL metadata, reflinks, disk growth and optional physical reservation, checkpoints and encrypted replicated backups | Restore, filesystem capacity and live-growth qualification |
| Networking | IPv4 namespace isolation, bounded IPAM and shared reservations, permitted port publication, traffic limits and policy logs | Qualified routing, rollback, denial and exposure tests |
| Security | Unprivileged gateway, independent peer and signed request checks, tenant RBAC and durable audit | Threat review, dependency scan and live isolation verification |
| REST, CLI and SDKs | Documented local and hosted API, lifecycle and execution histories, Python and TypeScript streaming | Independent deployment and end-to-end contract checks |
| Observability | Prometheus request, lifecycle and allocation metrics, OTLP HTTP span export | Collector, rate and operational validation |
| Hosted control plane | Scoped guest relay, quota-based placement, leased jobs, enrolled node reporting, billing and administrator dashboard | PostgreSQL transaction, concurrency and multi-node acceptance |
| Images and managed recovery | Signed tenant image publication, verified node cache, encrypted replica restore and fenced cold recovery | Publisher deployment and external fencing procedure qualification |
| Distribution | Debian and RPM recipes, locked runtime artifacts, archive SBOM and signing support, checksum-checked database upgrades | Package installation, signing key approval and signed activation |
| QA and benchmarks | Regression case source, hardware probes and qualified-host lifecycle benchmark harness | Runtime tests and measured benchmarks remain deferred |
