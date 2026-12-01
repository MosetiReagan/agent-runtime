# Release readiness

Current source increment: **0.1.0-dev.7**. The exact clean `7532ae8` host-agent
artifact passed fresh local qualification, all 25 software checks and bounded
concurrent/backlog/guest-tier reference measurements on December 1.
[Dev.7 evidence](audits/evidence/dev7-local-20261201-7532ae8/README.md) ·
[Engineering disposition](audits/DEV7_COMPLETION_2026-12-01.md).
Historical dev.6 host-agent artifacts built from `1d00750` and `df5863c` also
passed their local profiles. The
[December 1 follow-up](audits/evidence/dev6-local-20261201-df5863c/README.md) also
records startup-gate and package checks. Routed, hosted, and hardened profiles,
and any rebuilt artifact, require their own fresh evidence. Software verification
cannot inherit the hardware results below.

The project is now named **Runstead**. The host qualification reports below
retain their original artifact names and checksums; the rename does not extend
their measured scope to new binaries. [Naming and migration](RENAMING.md)

**Independent review has been received; production release still requires
operational acceptance and release-owner records.** The project owner supplied a
[second independent review of `afacbe6`](audits/SECOND_INDEPENDENT_REVIEW_DEV6.md)
reporting all prior Critical/High findings fixed, no new exploitable security
finding and no Critical/High licensing findings. The follow-up branch implements
installation/preflight, stream admission, capacity configuration, signing-procedure
and licensing-metadata remediations. Dev.7 completes the additional engineering
follow-ups and records local performance measurements; independent acceptance
and owner decisions stay open. Review completion does not establish production signing ownership
or a successful independent installation.

The runtime passed dedicated single-node and two-node KVM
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
| M7 security, stress, recovery and benchmark qualification | Independent security/licensing review received for `afacbe6`, with no Critical/High findings. Dev.7 dependency scans, recovery, concurrent HTTP/SQL/backlog and real-guest tier reference budgets passed; independent production-performance reproduction and other-profile acceptance remain open |

Production distribution still needs the external review/acceptance records,
trusted publisher keys, production signing ownership and independent
install/upgrade acceptance. Current local measurements include concurrent
HTTP/SQL routes, controlled dispatch/billing backlogs and real-guest tiers at
concurrency 1/2/4. They establish local regression references; production SLOs,
physical storage limits, maximum density and cross-zone performance are unqualified.
[Full evidence](TEST_EVIDENCE.md)


The development roadmap adds explicit profile gates, bounded PostgreSQL pools,
admission isolation, resize reconciliation, database restore drills and client
contracts. See [implementation record](audits/ENGINEERING_IMPLEMENTATION.md),
[release policy](RELEASE_POLICY.md), [capacity model](operations/CAPACITY.md), and
[independent operator acceptance](INDEPENDENT_ACCEPTANCE.md).
Private vulnerability reporting is configured. The supplied independent review
is recorded separately from its remediation. Production signing ownership,
independent operator acceptance and real-profile performance reproduction remain
open acceptance gates.


Fresh local-profile runs qualified exact dev.6 host-agent artifacts built from
`6c459ee` and `1d00750` with their recorded signed guest inputs. The latest run
passed the two-guest lifecycle, resource, recovery, strict-evidence, and benchmark
smoke checks. It used a network-disabled profile and same-host backup replica;
it adds no routed, hosted, cross-zone, or hardened-profile qualification.
[Earlier evidence](audits/evidence/dev6-local-20261130/README.md) ·
[Current-source evidence](audits/evidence/dev6-local-20261130-1d00750/README.md).
The strict gate rejects assigning these results to another source/artifact
identity.

The follow-up branch implements the high-priority installation/preflight and
relay-capacity remediations from the second review, adds bounded capacity
configuration, migration diagnostics, atomic/histogram metrics, key-ceremony
guidance, package metadata and first-party notice. These changes are now covered
by fresh local-profile evidence for the exact `df5863c` host-agent artifact,
including 41 lifecycle measurements, resource/recovery checks and strict
evaluation. An adapted packaged host unit passed preflight and rejected an
insufficient-storage configuration before starting its runtime; archive, Debian
and RPM checks passed. This does not establish independent package installation,
reboot acceptance or another profile. Concurrent load, backlog-drain, scale-tiered
performance thresholds and independent guided installation remained open after
that run. [Follow-up evidence](audits/evidence/dev6-local-20261201-df5863c/README.md).

Dev.7 subsequently passed the five-tenant, 100-client mixed-route workload with
held relays and 100-job/100-event backlog drains under an explicit 250 ms warmed
local p95 budget. Thirty-six real-guest iterations at concurrency 1/2/4 passed
their predeclared reference budgets. Failed predecessor trials are retained;
all 42 successful-run machines were destroyed and the temporary unit removed.
Independent guided installation, production objective adoption/reproduction and
other intended profiles still require their own records.
[Exact-artifact dev.7 evidence](audits/evidence/dev7-local-20261201-7532ae8/README.md).
