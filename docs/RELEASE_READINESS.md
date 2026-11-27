# Release readiness

Decision: **DO NOT RELEASE 0.1.0. No production-readiness claim.**

| Acceptance gate | Status |
|---|---|
| M0 actual compatible KVM guest boot | BLOCKED |
| M0 actual jailed host/guest transport | BLOCKED |
| M0 guest network/storage feasibility | BLOCKED |
| M1 actual create/exec/stop/destroy/supervision/cleanup | NOT_IMPLEMENTED |
| M2 persistent restart/checkpoint restore/authorization | NOT_IMPLEMENTED |
| M3 tested isolation/egress/auth/resource enforcement | NOT_IMPLEMENTED |
| M4 independently usable API/CLI/SDK | NOT_IMPLEMENTED |
| M5 clean install/upgrade/backup/license audit | NOT_IMPLEMENTED |
| M6 hosted multi-tenant/multi-node operation | NOT_IMPLEMENTED |
| M7 security/load/failure/recovery qualification | NOT_IMPLEMENTED |

Apache-2.0 canonical license is included; Go code has no third-party dependencies.
Kernel/VMM/images remain external artifacts with separate audit obligations.
Dependency scanning, SBOM, supported pinned artifact lock, signing, reproducible
release qualification and security reporting channel are incomplete. All proposed
startup/API/exec/memory targets remain unmeasured. No 0.1.0 tag or release is created.

Latest code increment is unbuilt/untested at user request. Earlier local passes
do not qualify the changed CLI or new artifact/image/evidence tooling. Release
remains blocked, including the missing supported pinned artifact lock.
