# Final implementation audit

The software audit began at `add16b3`. The tested software and local
`0.1.0-dev.3` packages come from
`926381bc1370c58c4e146ff7c71833f9a4f3451a`. [Initial audit](INITIAL_IMPLEMENTATION_AUDIT.md)
The qualification follow-up adds the pinned guest builder, license inventory,
and reproducibility evidence. [Final test report](FINAL_TEST_REPORT.md)

## Capability comparison

| Status | Baseline | Final |
|---|---:|---:|
| VERIFIED_IMPLEMENTED | 8 | 76 |
| IMPLEMENTED_UNVERIFIED | 64 | 29 |
| PARTIALLY_IMPLEMENTED | 19 | 0 |
| NOT_IMPLEMENTED | 14 | 0 |
| MOCK_ONLY | 0 | 0 |
| BLOCKED_INFRASTRUCTURE | 7 | 7 |
| Total | 112 | 112 |

The denominator is 105 software capabilities, or 112 entries minus seven
physical acceptance entries. Verified and implemented-unverified each count
as one implemented capability. Partial, mock-only, and missing count as zero.
The baseline was `(8 + 64) / 105 = 68.6%`. For the dedicated-host
candidate, the final score is `(76 + 29) / 105 = 100%`. Direct software
verification covers `76 / 105 = 72.4%` of the software entries.
[Baseline matrix](FEATURE_COMPLETENESS_MATRIX.md) · [Final matrix](FINAL_FEATURE_COMPLETENESS_MATRIX.md)

## Implementation changes

| Area | Audit findings and changes |
|---|---|
| Lifecycle and backend | Kept failed create replay consistent, kept interrupted cleanup journaled, independently tested the Firecracker configuration and process identity code, and added a qualified-host cgroup and recovery probe. |
| Guest, storage, and network | Exercised the actual guest HTTP handlers, preserved split UTF-8 in streaming, added explicit disposable root disks and checkpoint deletion, verified encrypted backup restore, and tested that forwarding stays disabled after a rule installation error. |
| Privilege and audit | Rejected credential digests mapped to multiple tenants, separated credential forwarding by gateway surface, kept HTTP method failures structured, and durably recorded hosted administrative attempts. |
| Hosted control plane | Tested PostgreSQL schema application, tenant roles and revocation, quota and placement, stale leases, usage replay, billing signatures, and fenced reassignment. Added bounded inventory queries and documented the node and administrator contracts. |
| API, CLI, and SDKs | Added pagination, preserved automatic full listing in the CLI and SDKs, added stopped-checkpoint deletion, tested bounded GET retries, and exercised the developer workflow through a test-only backend. |
| Deployment and release | Added a packaged control-plane service, runtime guest image profiles, Go redistribution notices, a CI workflow, and separate verification groups with structured logs. Built Debian, RPM, and an unsigned local archive. |
| Qualification guest | Verified the pinned Ubuntu and Amazon Linux inputs, built and reproduced the ext4 root disk, authenticated the signed manifest, and staged the candidate for dedicated-host tests. |

The release checks verified temporary-key signing and a scratch activation and
rollback. Two dependency scans reported zero findings. Live VMM and network
isolation remain separate from the tested software boundary. Independent security
and redistribution approval, and production signing remain open release gates.
[Limitations](FINAL_KNOWN_LIMITATIONS.md) · [Release readiness](RELEASE_READINESS_REPORT.md)

## Change inventory

The tested revision adds 34 files and modifies 44 relative to the baseline.
The later evidence commit adds the final audit, matrix, test report, known
limitations and release-readiness report, and updates the project status,
tracker, changelog and historical verification index.

The qualification follow-up adds `scripts/build_qualification_guest.py`,
`images/qualification/inputs.lock.json`, and `images/qualification/mke2fs.conf`.
It extends the ext4 integration and release archive tests and provides the
dedicated-host installation and transfer procedure.
[Qualification guest setup](../deployment/QUALIFICATION_GUEST.md)

<details>
<summary>Files in the tested change set</summary>

```text
A	.github/workflows/verification.yml
M	Makefile
M	README.md
M	cmd/cli/remote.go
M	configs/api.example.json
A	configs/control-plane.example.json
A	control-plane/migrations/009_machine_inventory.sql
M	deployments/packages/agent-runtime.spec
A	deployments/systemd/agent-runtime-control-plane.service
M	deployments/systemd/agent-runtime.conf
A	docs/VERIFYING.md
M	docs/api/API_REFERENCE.md
M	docs/api/ERROR_CODES.md
M	docs/api/openapi.json
M	docs/architecture/STORAGE_DESIGN.md
A	docs/audits/FEATURE_COMPLETENESS_MATRIX.md
A	docs/audits/INITIAL_IMPLEMENTATION_AUDIT.md
A	docs/audits/NEXT_INFRASTRUCTURE_TEST_PLAN.md
M	docs/deployment/CONTROL_PLANE.md
M	docs/deployment/INSTALLATION.md
M	docs/deployment/SELF_HOSTED.md
M	images/base/README.md
A	internal/controlplane/audit.go
A	internal/controlplane/billing_test.go
M	internal/controlplane/postgres.go
M	internal/controlplane/server.go
M	internal/execution/guest.go
M	internal/execution/stream.go
A	internal/execution/stream_test.go
M	internal/gateway/run.go
A	internal/gateway/run_test.go
A	internal/lifecycle/state_test.go
M	internal/machine/postgres.go
M	internal/machine/store.go
M	internal/networking/manager.go
M	internal/networking/routed.go
A	internal/networking/routed_test.go
A	internal/node/config_test.go
M	internal/node/run.go
A	internal/observability/metrics_test.go
M	internal/relay/relay.go
M	internal/runtime/engine.go
M	internal/runtime/operations.go
M	internal/runtime/operations_test.go
A	internal/security/pagination.go
M	internal/security/validation.go
M	internal/server/server.go
M	internal/storage/checkpoints.go
A	internal/storage/storage_test.go
M	internal/virtualization/firecracker/backend.go
A	internal/virtualization/firecracker/configure.go
A	internal/virtualization/firecracker/configure_test.go
A	internal/virtualization/firecracker/discard.go
A	internal/virtualization/firecracker/supervisor_linux_test.go
A	pkg/api/routes.go
M	pkg/api/types.go
M	scripts/audit_dependencies.sh
M	scripts/build.sh
M	scripts/build_guest_rootfs.sh
M	scripts/collect_qualification.py
M	scripts/firecracker_proof.py
M	scripts/package.sh
A	scripts/qualify_host.py
M	scripts/qualify_runtime.py
M	scripts/release.sh
M	scripts/storage_probe.py
A	scripts/verify.py
A	scripts/verify_database.py
A	scripts/verify_release.py
A	scripts/verify_source.py
M	sdk/python/agent_runtime/__init__.py
M	sdk/typescript/src/index.ts
A	tests/integration/postgres_test.go
A	tests/integration/test_guest_image.py
A	tests/integration/workflow.py
A	tests/integration/workflow_test.go
A	tests/test_host_qualification.py
A	tests/test_sdk.py
```

</details>
