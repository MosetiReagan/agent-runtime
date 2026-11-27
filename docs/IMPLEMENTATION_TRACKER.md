# Implementation tracker

IMPLEMENTED indicates source is present. TESTED identifies a recorded test
result, and VERIFIED identifies a behavior observed in the relevant environment.
EXPERIMENTAL indicates that acceptance is open. BLOCKED indicates an unavailable
prerequisite. NOT_IMPLEMENTED indicates missing source.

| Capability | Status | Evidence or scope |
|---|---|---|
| Repository and host audit | IMPLEMENTED, VERIFIED | [Host audit](architecture/INITIAL_ENVIRONMENT_AUDIT.md) |
| Doctor, early artifact tooling, and scratch probes | IMPLEMENTED, EXPERIMENTAL | [Recorded checks by revision](TEST_EVIDENCE.md) |
| Local lifecycle, VM supervision and guest agent | IMPLEMENTED, EXPERIMENTAL | Qualified KVM guest lifecycle remains BLOCKED |
| Network attach, policy and cleanup | IMPLEMENTED, EXPERIMENTAL | Real-guest enforcement remains BLOCKED |
| Per-machine disk sizing, checkpoints and backups | IMPLEMENTED, EXPERIMENTAL | Real-guest persistence and recovery remain BLOCKED |
| CLI, OpenAPI and SDK transport | IMPLEMENTED, EXPERIMENTAL | End-to-end checks deferred |
| Local packages, manifest signing and binary rollback | IMPLEMENTED source, EXPERIMENTAL | Package installation and signed activation deferred |
| PostgreSQL placement and initial hosted dispatch | IMPLEMENTED, EXPERIMENTAL | PostgreSQL and node integration deferred |
| Hosted guest API, billing, managed storage and failover | NOT_IMPLEMENTED | [Control plane](deployment/CONTROL_PLANE.md) |
| Production security acceptance and benchmarks | BLOCKED | [Release readiness](RELEASE_READINESS.md) |

The [requirements matrix](MASTER_REQUIREMENTS_MATRIX.md) tracks source gaps separately
from acceptance evidence.
