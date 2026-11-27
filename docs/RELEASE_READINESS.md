# Release readiness

**Release is blocked.** The runtime remains experimental.

Dev.3 passed local software verification and scratch signed activation.
Production approval awaits qualified-host and independent release review.
[Release readiness report](audits/RELEASE_READINESS_REPORT.md)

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

Keep the Apache-2.0 dependency and license audit open for the runtime,
Firecracker, kernel and guest images. The project still needs a supported
dependency lock, trusted publisher keys and verified release inputs. Benchmark
targets remain unmeasured. [Evidence](TEST_EVIDENCE.md)
