# Implementation tracker

Labels: IMPLEMENTED = working code exists; TESTED = relevant executed tests pass;
VERIFIED = target behavior observed in the recorded environment; EXPERIMENTAL =
not production qualified; BLOCKED = external prerequisite unavailable;
NOT_IMPLEMENTED = no implementation. Labels do not imply each other or milestone
completion. PASS/WARN/FAIL in doctor are separate diagnostic check results.

| Capability | Status | Evidence/scope |
|---|---|---|
| Repository and host audit | IMPLEMENTED, VERIFIED | architecture/INITIAL_ENVIRONMENT_AUDIT.md; evidence/initial-host.json |
| Go doctor/JSON/exit policy | IMPLEMENTED, TESTED, EXPERIMENTAL | execution/build/test results in TEST_EVIDENCE.md |
| Actual empty KVM VM probe | IMPLEMENTED | real result in evidence/doctor.json, no guest-boot inference |
| Firecracker API/vsock proof tool | IMPLEMENTED, EXPERIMENTAL | actual guest path BLOCKED; pure helpers tested separately |
| Guest echo diagnostic | IMPLEMENTED, EXPERIMENTAL | challenge-validation tests; guest execution BLOCKED |
| Scratch storage feasibility | IMPLEMENTED, EXPERIMENTAL | actual reflink/integrity results in evidence/checks.json |
| Architecture/threat design | IMPLEMENTED, EXPERIMENTAL | requirements, not active enforcement |
| Jailer/seccomp/cgroup verification | BLOCKED | external process proof and enforcement not independently observed |
| Guest networking/storage feasibility | BLOCKED | M0 real guest and approved networking required |
| M1 runtime/backend/host-agent/guest-agent | NOT_IMPLEMENTED | M0 gate not passed |
| M2 runtime persistence/quotas/checkpoints/backup | NOT_IMPLEMENTED | scratch probe is not storage engine |
| M3 egress/auth/authz/audit/security regressions | NOT_IMPLEMENTED | no services exposed |
| M4 REST/OpenAPI/SDK/runtime commands/streaming | NOT_IMPLEMENTED | doctor only |
| M5 installers/upgrades/release artifacts | NOT_IMPLEMENTED | no release |
| M6 hosted control plane/scheduler/billing | NOT_IMPLEMENTED | no commercial dependency |
| M7 production qualification/benchmarks | NOT_IMPLEMENTED | no release claims |

## Latest increment (not executed)

| Capability | Status | Scope |
|---|---|---|
| Strict artifact manifest and streaming SHA256 verifier | IMPLEMENTED, EXPERIMENTAL | NOT TESTED; signatures NOT_IMPLEMENTED |
| CLI artifacts verify | IMPLEMENTED, EXPERIMENTAL | NOT BUILT/TESTED after CLI changes |
| Evidence collector and unsigned digest index | IMPLEMENTED, EXPERIMENTAL | NOT EXECUTED |
| Mount-free ext4 diagnostic image helper | IMPLEMENTED, EXPERIMENTAL | NOT EXECUTED; trusted source root required |
| New artifact validation/parser/CLI tests | IMPLEMENTED | NOT EXECUTED, deferred by user |

Earlier TESTED labels refer to the prior code revision. Changed CLI wiring has
not been regression-tested. M0 actual guest acceptance remains BLOCKED.

## Runtime source increment (acceptance unverified)

| Component | Source status | Acceptance |
|---|---|---|
| Typed API/lifecycle/local durable metadata | IMPLEMENTED, EXPERIMENTAL | NOT TESTED |
| Jailed Firecracker launcher and guest readiness | IMPLEMENTED, EXPERIMENTAL | BLOCKED KVM |
| Guest command execution, cancellation, bounded files | IMPLEMENTED, EXPERIMENTAL | NOT TESTED; guest boot BLOCKED |
| Local authenticated API and admission | IMPLEMENTED, EXPERIMENTAL | NOT TESTED |
| Stopped disk copies/digest restore | IMPLEMENTED, EXPERIMENTAL | NOT TESTED; atomicity/locking incomplete |
| Python SDK and example | IMPLEMENTED, EXPERIMENTAL | NOT TESTED |
| systemd/build examples | IMPLEMENTED, EXPERIMENTAL | NOT INSTALLED/QUALIFIED |

Earlier NOT_IMPLEMENTED rows remain applicable to unlisted components. No milestone
is complete. All security limitations are blockers, not infrastructure-only tests.

## Interface/network planning increment

- Runtime CLI: IMPLEMENTED, EXPERIMENTAL; compilation only.
- NDJSON guest/API output streaming: IMPLEMENTED, EXPERIMENTAL; NOT TESTED.
- TypeScript SDK: IMPLEMENTED source, EXPERIMENTAL; NOT BUILT/TESTED.
- Python Unix API transport: IMPLEMENTED source; NOT TESTED.
- OpenAPI: IMPLEMENTED experimental source contract; NOT contract-tested.
- Checkpoint/lifecycle serialization: IMPLEMENTED; NOT TESTED.
- Derived VMM identities: IMPLEMENTED with active-process collision check; durable
  allocator remains NOT_IMPLEMENTED.
- Namespace/TAP/veth/policy scaffold: IMPLEMENTED, EXPERIMENTAL; routed NAT/IPAM
  and runtime integration NOT_IMPLEMENTED; connectivity BLOCKED/unverified.

## Network/control-plane/tooling increment

- Routed network/NAT plan generation and opt-in apply: IMPLEMENTED, EXPERIMENTAL;
  no actual network execution, not wired to runtime backend.
- PostgreSQL schema/repository and reservation method: IMPLEMENTED, EXPERIMENTAL;
  database not contacted, semantics NOT TESTED.
- Control-plane daemon/key auth/org create/list: IMPLEMENTED, EXPERIMENTAL; all
  unimplemented hosted routes explicitly return 501 rather than fake success.
- Authenticated Prometheus counters: IMPLEMENTED, EXPERIMENTAL; not load tested.
- Install/development archive scripts and DB Compose example: IMPLEMENTED; not run.
- API latency collector: IMPLEMENTED; not run, no results claimed.

MASTER_REQUIREMENTS_MATRIX.md is the current source-completeness audit.
