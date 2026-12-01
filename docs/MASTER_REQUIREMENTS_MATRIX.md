# Master requirements matrix

| Area | Source coverage | Remaining qualification or scope |
|---|---|---|
| Host qualification | Guest boot, authenticated transport, lifecycle, cgroups, owned VMM recovery, routed enforcement and resource cleanup observed on dedicated KVM hosts | Cross-zone acceptance and independent release review |
| Runtime lifecycle | Per-machine concurrency, idempotent operation journal, persistent lifecycle, fenced same-machine recovery and cleanup verified | Legacy unjournaled jails still require operator reconciliation |
| Firecracker and guest agent | Pinned signed guest, Jailer, cgroups, authenticated vsock, exec and filesystem growth observed on real hosts | Intended-profile acceptance and production publisher keys |
| Persistence | File and PostgreSQL metadata, live disk growth, filesystem checkpoints, encrypted local/off-host restore and corruption rejection verified | Off-host replication policy and recovery point follow the latest completed backup |
| Networking | Real namespaces, TAP, nftables isolation, routed allow/deny, ingress allow/deny and immediate flow cleanup observed | Cross-zone routing and production exposure configuration |
| Security | Tenant isolation, signed relay, direct TLS, EC2 fencing, dependency scans, audit/metering and process cleanup observed; second independent review received for `afacbe6` | Review follow-ups include stream admission fairness and capacity configuration; operational acceptance remains open |
| REST, CLI and SDKs | API/SDK lifecycle and contracts plus CLI streaming execution and binary upload/download tested | Independent quickstart review remains open |
| Observability | Prometheus metrics and audit evidence tested; OTLP export now detects partial collector rejection | Independent collector/rate/redaction review |
| Hosted control plane | PostgreSQL, two real KVM nodes, private TLS relay, queued lifecycle, tenant/quota checks, metering and reservation release passed | Production external billing receiver is not qualified |
| Images and managed recovery | Signed image checks and verified off-host encrypted backup restore; real same-ID recovery after external source fencing passed | Publisher deployment and cross-zone disaster recovery |
| Distribution | Debian and RPM packages, verified installed dev.5.2 KVM package, SBOM, scratch signing/activation and rollback, migration checks passed; independent licensing review received | Licensing-metadata follow-ups, production signing procedures/keys, startup/preflight fixes and independent install/upgrade acceptance |
| QA and benchmarks | Software verification passed; dev.5.2 two-node KVM acceptance and exact dev.6 local profiles passed; 250 API samples and local guest smoke measurements retained | Representative guest/storage/concurrency measurements, approved thresholds and cross-zone acceptance remain open |

The detailed capability rows in [the feature completeness matrix](audits/FINAL_FEATURE_COMPLETENESS_MATRIX.md)
record implementation coverage. This acceptance summary distinguishes observed
host behavior from the [independent review's open findings](audits/SECOND_INDEPENDENT_REVIEW_DEV6.md)
and production acceptance work.
