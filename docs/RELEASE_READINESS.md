# Release readiness

**Release is blocked.** The runtime remains experimental.

The dev.5.2 corrective qualification on 2026-11-29 passed the full nonrouted
and routed suites on the dedicated KVM host, including persistent restart,
filesystem and encrypted backup restore, owned VMM termination recovery,
network allow/deny and observed resource cleanup. It reuses the signed dev.4
guest and pinned Firecracker/Jailer pair. Two-node fencing and off-host
recovery remain BLOCKED_INFRASTRUCTURE; independent release review is pending.
[Latest real-host report](audits/KVM_QUALIFICATION_DEV5_2026-11-29.md)

The historical dev.3 provisioning and dev.4 persistent restart failures remain
recorded. The latest report retains the exit evidence and regressions used
to choose each corrective fix.
[Dev.3 report](audits/KVM_QUALIFICATION_2026-11-29.md) ·
[Dev.4 evidence](audits/FINAL_TEST_REPORT.md#dev4-retest-candidate)

| Acceptance gate | Status |
|---|---|
| M0 qualified KVM, real guest boot and authenticated transport | PASSED on dedicated test host |
| M1 create, exec, stop, restart, destroy and recovery on a qualified host | PASSED on dedicated test host |
| M2 persistent restart, backup restore and storage authorization | Local restore PASSED; off-host recovery BLOCKED_INFRASTRUCTURE |
| M3 real egress isolation, auth and enforcement verification | PASSED with controlled allow/deny fixtures |
| M4 independent quickstart and usable local API, CLI and SDKs | PENDING |
| M5 package installation, signed upgrade and independent restore | PENDING |
| M6 hosted multi-tenant and multi-node operation | BLOCKED_INFRASTRUCTURE for two-node acceptance |
| M7 security, stress, recovery and benchmark qualification | PENDING |

Production distribution still needs independent security and licensing
review and trusted publisher keys. Benchmark targets remain unmeasured.
[Evidence](TEST_EVIDENCE.md)
