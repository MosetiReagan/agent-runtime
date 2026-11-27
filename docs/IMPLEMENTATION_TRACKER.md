# Implementation tracker

IMPLEMENTED indicates source is present. TESTED identifies an executed test
result. VERIFIED identifies behavior observed in the relevant environment.
EXPERIMENTAL indicates open acceptance gates. BLOCKED indicates an unavailable
prerequisite.

| Capability | Status | Evidence or scope |
|---|---|---|
| Host audit and early qualification probes | IMPLEMENTED, VERIFIED | [Recorded development environment](architecture/INITIAL_ENVIRONMENT_AUDIT.md) |
| Firecracker and Jailer distribution lock | IMPLEMENTED, VERIFIED | Upstream archive and binary digests verified |
| Local lifecycle, API split, guest execution and network | IMPLEMENTED, EXPERIMENTAL | Qualified KVM execution remains BLOCKED |
| Disk growth, checkpoints and encrypted replicated restore | IMPLEMENTED, EXPERIMENTAL | Real filesystem and recovery qualification open |
| SDKs and OpenAPI | IMPLEMENTED, EXPERIMENTAL | Artifact builds and syntax checks only |
| Hosted roles, relay, metering, images and recovery | IMPLEMENTED, EXPERIMENTAL | PostgreSQL integration and cold-failover trials deferred |
| Release artifacts and migration tooling | IMPLEMENTED, EXPERIMENTAL | Package and signing acceptance open |
| Full production qualification | BLOCKED | [Release readiness](RELEASE_READINESS.md) |

See the [requirements matrix](MASTER_REQUIREMENTS_MATRIX.md) and [verification record](TEST_EVIDENCE.md).
