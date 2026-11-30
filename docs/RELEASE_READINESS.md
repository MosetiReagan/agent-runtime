# Release readiness

Current source increment: **0.1.0-dev.6**. The exact host-agent artifact built
from `1d00750` passed the local profile. Routed, hosted, and hardened profiles,
and any rebuilt artifact, require their own fresh evidence. Software verification
cannot inherit the hardware results below.

The project is now named **Runstead**. The host qualification reports below
retain their original artifact names and checksums; the rename does not extend
their measured scope to new binaries. [Naming and migration](RENAMING.md)

**Release remains blocked pending independent review and production release
ownership.** The runtime passed dedicated single-node and two-node KVM
qualification, including authenticated guest operation, routed network
enforcement, direct private TLS between nodes, off-host backup restore, and
same-machine-ID recovery after an externally observed EC2 source stop.
[Fenced recovery report](audits/FENCED_RECOVERY_2026-11-29.md) ·
[Single-node report](audits/KVM_QUALIFICATION_DEV5_2026-11-29.md) ·
[Two-node report](audits/KVM_TWO_NODE_2026-11-29.md)

The earlier dev.3 provisioning and dev.4 persistent restart failures remain
historical records. The corrective dev.5.2 runtime and its evidence retain the
fixes and regression checks for both failures.
[Dev.3 findings](audits/KVM_QUALIFICATION_2026-11-29.md) ·
[Dev.4 evidence](audits/FINAL_TEST_REPORT.md#dev4-retest-candidate)

| Acceptance gate | Status |
|---|---|
| M0 qualified KVM, real guest boot and authenticated transport | PASSED on two dedicated KVM hosts |
| M1 create, exec, stop, restart, destroy and recovery on a qualified host | PASSED; same-machine recovery after source fencing also passed |
| M2 persistent restart, backup restore and storage authorization | PASSED locally and from a verified off-host encrypted replica; backup RPO is the latest completed copy |
| M3 real egress isolation, auth and enforcement verification | PASSED with controlled routed allow/deny and ingress fixtures |
| M4 usable API, CLI and SDKs | Software workflow PASSED, including CLI streaming and binary file transfer; independent quickstart acceptance remains open |
| M5 package installation, signed upgrade and independent restore | Installed dev.5.2 package and signed guest passed host qualification; scratch signed activation/rollback and off-host restore passed; independent install/upgrade acceptance remains open |
| M6 hosted multi-tenant and multi-node operation | PASSED on two nodes, including direct private TLS, tenant isolation, metering, backup transfer and EC2-fenced recovery |
| M7 security, stress, recovery and benchmark qualification | Dependency scans and tested recovery passed; 250-sample API baseline recorded; independent security review and guest/storage/concurrency performance targets remain open |

Production distribution still needs independent security and licensing review,
trusted publisher keys, and independent install/upgrade acceptance. The API
latency sample is limited to one control-plane endpoint; no VM, storage, guest
execution, throughput, concurrency, or cross-availability-zone performance
claim is made.
[Full evidence](TEST_EVIDENCE.md)


The development roadmap adds explicit profile gates, bounded PostgreSQL pools,
admission isolation, resize reconciliation, database restore drills and client
contracts. See [implementation record](audits/ENGINEERING_IMPLEMENTATION.md),
[release policy](RELEASE_POLICY.md), and [independent operator acceptance](INDEPENDENT_ACCEPTANCE.md).
Private vulnerability reporting is configured; independent security and licensing
review, production signing ownership and real-profile performance reproduction
remain external acceptance gates.


Fresh local-profile runs qualified exact dev.6 host-agent artifacts built from
`6c459ee` and `1d00750` with their recorded signed guest inputs. The latest run
passed the two-guest lifecycle, resource, recovery, strict-evidence, and benchmark
smoke checks. It used a network-disabled profile and same-host backup replica;
it adds no routed, hosted, cross-zone, or hardened-profile qualification.
[Earlier evidence](audits/evidence/dev6-local-20261130/README.md) ·
[Current-source evidence](audits/evidence/dev6-local-20261130-1d00750/README.md).
The strict gate rejects assigning these results to another source/artifact
identity.
