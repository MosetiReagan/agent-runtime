# Master requirements matrix

The source below is experimental. The qualified-host acceptance gates remain open.

| Area | Implemented source | Remaining source work |
|---|---|---|
| Host qualification | Go doctor and actual host audit | Supported release, advisory and provenance lock |
| Runtime lifecycle | Local metadata, state transitions, idempotent creation, live process recovery, stop and destroy reconciliation | Per-machine operation concurrency and richer durable operation history |
| Firecracker and Jailer | Durable VMM identities, namespace attachment, cgroup verification and cleanup, read-only guest bootstrap | Broader recovery across unsupported legacy jails, production supervision qualification tooling |
| Guest agent | Authenticated vsock, command execution, cancellation, streaming, descriptor-relative files and graceful shutdown | Live credential expiry and rotation, configurable workload identity and completed execution retention |
| Persistence | Fixed-size reflink or sparse disks, stopped checkpoint restore, encrypted backups and retention | Runtime PostgreSQL metadata adapter, live disk resize, physical storage quotas, backup key rotation and managed replication |
| Networking | Routed IPv4 and NAT, deny-by-default firewall, guest configuration, rollback and address release | Port exposure, bandwidth controls, policy event collection and stronger multi-allocator IPAM |
| Security | Tenant scoping, key authentication, request limits, Jailer and hosted lifecycle audit | Unprivileged API and privileged helper split, local audit trail, signed image provenance and dependency review |
| REST and CLI | Local lifecycle, exec, file APIs, streaming, checkpoints and backups | Full response-contract coverage, lifecycle operation idempotency and durable error reporting |
| SDKs | Python and TypeScript source, Unix transport for Python, execution streaming | End-to-end qualification and API surface parity |
| Observability | Structured logs and authenticated Prometheus request metrics | OpenTelemetry spans and export, lifecycle, resource and usage instrumentation |
| PostgreSQL control plane | Enrollment, heartbeats, organization quotas, tenant key management, placement and leased lifecycle jobs | Hosted guest API routing, restart, state drift reconciliation and user and role management |
| Hosted services | Usage, billing and image schema | Usage metering, billing provider, hosted images and storage, admin UI and multi-node failover |
| Distribution | Installation tooling, Debian and RPM recipes, SPDX SBOM, optional manifest signing and binary rollback | Signed release inputs, reproducibility proof, dependency audit and coordinated database upgrades |
| QA and benchmarks | Early qualification tests, proof tools and API latency collection | Full runtime, recovery, security and stress coverage, real-machine benchmarks and release evidence |
