# Release readiness

**Release is blocked.** The runtime remains experimental.

The 2026-11-29 real KVM run failed native provisioning: the pinned guest's
filesystem resize tool received `EBUSY` under the pinned kernel's mounted-device
write policy, and the guest agent exited before authenticated readiness. KVM
access and actual Linux boot were observed; the remaining guest acceptance
checks have not passed. [Real-host qualification report](audits/KVM_QUALIFICATION_2026-11-29.md)

Dev.4 is the corrective test candidate. The packaged guest agent grew an ext4
test disk through the mounted filesystem and the software suite passed. A
real Firecracker rerun and independent release review remain pending.
[Dev.4 evidence](audits/FINAL_TEST_REPORT.md#dev4-retest-candidate) · [KVM retest](audits/NEXT_INFRASTRUCTURE_TEST_PLAN.md)

| Acceptance gate | Status |
|---|---|
| M0 qualified KVM, real guest boot and authenticated transport | BLOCKED |
| M1 create, exec, stop, restart, destroy and recovery on a qualified host | BLOCKED |
| M2 persistent restart, backup restore and storage authorization | BLOCKED |
| M3 real egress isolation, auth and enforcement verification | BLOCKED |
| M4 independent quickstart and usable local API, CLI and SDKs | PENDING |
| M5 package installation, signed upgrade and independent restore | PENDING |
| M6 hosted multi-tenant and multi-node operation | INCOMPLETE |
| M7 security, stress, recovery and benchmark qualification | PENDING |

Production distribution still needs independent security and licensing
review and trusted publisher keys. Benchmark targets remain unmeasured.
[Evidence](TEST_EVIDENCE.md)
