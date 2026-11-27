# Master directive implementation matrix

This is a source audit, not release acceptance. No milestone is marked complete.
Compilation is separate from tests; real KVM/network enforcement remains unverified.

| Area | Implemented source | Remaining implementation (not just infra tests) |
|---|---|---|
| Host qualification | Go doctor and actual host audit | supported release/advisory/provenance lock |
| Runtime lifecycle | local engine, transitions, admission/idempotency | robust orphan adoption, per-machine locks, full durable operations |
| Firecracker/Jailer | launch/configure/readiness/stop/destroy | durable identity reservations, namespace integration, cgroup cleanup, restart adoption |
| Guest agent | vsock RPC, exec/cancel/streams/files | proven AF_VSOCK descriptor handling, race-resistant paths, credential expiry, graceful shutdown |
| Persistence | atomic local metadata, disk copies/checkpoint digest restore | PostgreSQL runtime adapter, CoW integration, disk resize/quotas, encrypted backups/retention, atomic metadata |
| Networking | policy/namespace scaffold, routed/NAT plan and opt-in apply | runtime NIC/IPAM lifecycle wiring, guest config, rollback/idempotent cleanup, host-address checks |
| Security | local key hashes, tenant scoping, limits, Jailer configuration | narrow unprivileged API/helper split, durable audit, image signatures, dependency review |
| REST/CLI/OpenAPI | source for machine operations/streams/files/checkpoints | contract coverage, consistent guest error envelopes, robust retry semantics |
| SDKs | Python and TypeScript source | TypeScript build and end-to-end qualification, complete streaming Python interface |
| Observability | structured logs, authenticated Prometheus counters | OpenTelemetry spans/export, lifecycle/resource/usage metrics |
| PostgreSQL control plane | schema, repository, key auth/org create/list, transactional reservation | node enrollment/heartbeats integration, durable provisioning dispatch/reconciliation, complete RBAC/user/key/quota APIs |
| Hosted cloud | usage/billing/image schema | metering, billing delivery/provider, hosted storage/image distribution, admin UI, multi-node failover |
| Distribution | systemd examples, build/install/development archive scripts | deb/rpm packages, secure transactional upgrades/rollback, signed reproducible artifacts/SBOM |
| QA/benchmark | early local tests and API latency collector | runtime unit/integration/security/recovery/stress suites, all real-machine benchmarks |

The requirement that the entire product be complete except infrastructure tests
is NOT satisfied. These source gaps must be implemented before that claim is true.
No placeholders/501 responses are counted as working hosted capabilities.
