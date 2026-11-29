# Agent computer runtime

Experimental Go software for provisioning isolated Linux computers with Firecracker
and KVM. The self-hosted runtime provides machine lifecycle, guest execution and
file access, filesystem checkpoints, optional encrypted backups, and optional
routed IPv4 networking. The standalone control plane provides PostgreSQL
placement, role management, hosted guest access, usage delivery, signed image
distribution and recovery from replicated backups on fenced nodes.

```sh
make build
./bin/agent-runtime doctor --json --storage-path /approved/runtime-storage
./bin/agent-runtime artifacts verify --manifest /approved/artifacts.json --json
```

Build with Go 1.22 or later. The dev.5.2 runtime and signed dev.4 guest passed
single- and two-node KVM qualification, including routed isolation, encrypted
off-host backup and same-machine recovery after external EC2 fencing. The full
fenced recovery evidence and measured scope are in
[the latest qualification report](docs/audits/FENCED_RECOVERY_2026-11-29.md).
Independent security/licensing review, trusted production signing keys and full
performance qualification remain open; see [release readiness](docs/RELEASE_READINESS.md).

- [Runtime CLI](docs/api/RUNTIME_CLI.md), [OpenAPI](docs/api/openapi.json), and [SDKs](sdk)
- [Installation](docs/deployment/INSTALLATION.md), [upgrades](docs/deployment/UPGRADE.md), and [dedicated KVM testing](docs/audits/NEXT_INFRASTRUCTURE_TEST_PLAN.md)
- [Hosted control plane](docs/deployment/CONTROL_PLANE.md) and [network configuration](docs/architecture/NETWORK_IMPLEMENTATION.md)
- [Project status](docs/PROJECT_STATUS.md), [remaining requirements](docs/MASTER_REQUIREMENTS_MATRIX.md), and [acceptance evidence](docs/TEST_EVIDENCE.md)

`make verify` runs the software checks, including the private PostgreSQL and
simulated-backend suites. [Verification guide](docs/VERIFYING.md)

The earlier dev.3 and dev.4 failures remain recorded as historical evidence.
