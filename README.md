# PROJECT_NAME — agent computer runtime

Milestone 0 engineering work toward an open-source runtime that gives agents
isolated Linux computers. **No usable machine runtime is released yet.**
Version: 0.1.0-dev. Intended license: Apache-2.0, dependency audit pending.
The community core will not require a proprietary cloud. Hosted features come
later, through the same runtime boundary.

## Available now

- Go qualification CLI with human/JSON output, actual KVM device/API probe,
  empty-VM creation check, cgroups, capabilities, storage and package inspection.
- An opt-in real Firecracker API/vsock proof against an operator-started jailed VMM.
- Bounded scratch filesystem reflink/integrity probe and local unit tests.
- Initial architecture, threat model and unmodified raw qualification evidence.
- New artifact manifest verifier, evidence collector and rootfs population helper
  (EXPERIMENTAL; compilation and tests deferred in the latest increment).

```sh
make build
./bin/agent-runtime doctor
./bin/agent-runtime doctor --json --storage-path .
make test vet
# New artifact tooling: build/test execution deferred for this increment.
# Complete a trusted manifest before use; the checked-in example intentionally fails.
./bin/agent-runtime artifacts verify --manifest /approved/artifacts.json --json
python3 scripts/storage_probe.py --directory .
python3 scripts/firecracker_proof.py --output .artifacts/firecracker-proof.json
```

Use Go 1.22+ and Python 3.10+. `doctor` exits 0 for supported/limited preflight,
1 for unsupported and 2 for usage errors. It creates/closes an empty ephemeral KVM
VM if allowed; no guest vCPU runs. It never installs software, changes device
permissions or alters host networks. PATH must be controlled by the local operator.
`SUPPORTED` refers to preflight only, never guest boot or security qualification.
The diagnostic proof exits 2 for BLOCKED, 1 for FAILED and 0 for actual guest echo.
No mock/container can satisfy a hardware gate.

Start with [status](docs/PROJECT_STATUS.md), [actual host audit](docs/architecture/INITIAL_ENVIRONMENT_AUDIT.md),
[test evidence](docs/TEST_EVIDENCE.md) and [qualified-host boot procedure](docs/deployment/HARDWARE_REQUIREMENTS.md).
Read [limitations](docs/KNOWN_LIMITATIONS.md) before running any diagnostics.

Runtime engine, host/guest execution agents, REST/OpenAPI, SDKs, persistence,
network enforcement, control plane, installers and production qualification are
NOT_IMPLEMENTED. See the tracker for distinct implementation/test/verification
statuses. No startup benchmark or tenant-isolation claim exists.

`example.org/agent-runtime` is a placeholder module namespace. Independent
[brand candidates](docs/BRAND_CANDIDATES.md) are separate, unverified suggestions.

## New runtime source (not release qualified)

A first runtime vertical slice is now present under cmd/{runtime,host-agent,guest-agent},
internal/{runtime,machine,virtualization,execution,server,storage}, pkg/{api,protocol}
and sdk/python. This supersedes earlier statements of source absence for those
modules. It does not make the runtime independently deployable or secure: see
docs/PROJECT_STATUS.md and docs/KNOWN_LIMITATIONS.md for source/security gaps.
Do not expose it or use it for untrusted multi-tenant workloads.

## Continued interface implementation

Runtime CLI commands and guest/API NDJSON output streaming are now implemented
in source. See docs/api/RUNTIME_CLI.md and docs/api/openapi.json. Python supports
the local Unix API; TypeScript source is in sdk/typescript. Network policy/scaffold
code exists but working routed guest networking is incomplete and disabled.
These additions do not change the experimental, unqualified release decision.

## Current completeness audit

See docs/MASTER_REQUIREMENTS_MATRIX.md for the source-by-source gaps against the
master directive. Recent code adds routed network planning/application, PostgreSQL
control-plane foundations, metrics and installation/development-archive tooling.
None changes the no-release decision. Whole-product completion is not claimed.
