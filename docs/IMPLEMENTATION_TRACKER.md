# Implementation tracker

IMPLEMENTED indicates source is present. TESTED identifies an executed test
result. VERIFIED identifies behavior observed in the relevant environment.
EXPERIMENTAL indicates open acceptance gates. BLOCKED indicates an unavailable
prerequisite.

| Capability | Status | Evidence or scope |
|---|---|---|
| Host audit and early qualification probes | IMPLEMENTED, VERIFIED | [Recorded development environment](architecture/INITIAL_ENVIRONMENT_AUDIT.md) |
| Firecracker and Jailer distribution lock | IMPLEMENTED, VERIFIED | Upstream archive and binary digests verified |
| Local lifecycle, API split, guest execution and network | IMPLEMENTED, TESTED | Simulated backend and dedicated-host dev.5.2 KVM qualification passed. The dev.6 local profile passed for exact artifacts from `6c459ee` and `1d00750`; the latter is network-disabled. Rebuilt artifacts need their own profile evidence. |
| Disk growth, checkpoints and encrypted replicated restore | IMPLEMENTED, TESTED | Real disk growth passed on the qualified dev.5.2 hosts. Off-host restore and fenced recovery passed in the two-node test; the dev.6 local profile exercised same-host test replication only. |
| SDKs and OpenAPI | IMPLEMENTED, TESTED | Python wheel installed, SDK and CLI workflow passed, and TypeScript and OpenAPI checks passed. |
| Hosted roles, relay, metering, images and recovery | IMPLEMENTED, TESTED | PostgreSQL roles, usage, placement, off-host encrypted restore, and two-node recovery after external fencing passed on the qualified dev.5.2 artifacts. New builds require artifact-bound qualification. |
| Release artifacts and migration tooling | IMPLEMENTED, TESTED | Debian, RPM, archive reproduction, scratch signed activation and nine migrations verified. |
| Full production qualification | BLOCKED | [Release readiness](RELEASE_READINESS.md) |

[Detailed feature matrix](audits/FINAL_FEATURE_COMPLETENESS_MATRIX.md) · [Verification record](audits/FINAL_TEST_REPORT.md)
