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

Build with Go 1.22 or later. Host qualification uses the KVM API to create and
close an empty VM when permitted. Actual guest boot and isolation still need a
qualified Linux x86-64 host. Follow the [hardware requirements](docs/deployment/HARDWARE_REQUIREMENTS.md)
and [self-hosted walkthrough](docs/deployment/SELF_HOSTED.md).

- [Runtime CLI](docs/api/RUNTIME_CLI.md), [OpenAPI](docs/api/openapi.json), and [SDKs](sdk)
- [Installation](docs/deployment/INSTALLATION.md), [upgrades](docs/deployment/UPGRADE.md), and [dedicated KVM testing](docs/audits/NEXT_INFRASTRUCTURE_TEST_PLAN.md)
- [Hosted control plane](docs/deployment/CONTROL_PLANE.md) and [network configuration](docs/architecture/NETWORK_IMPLEMENTATION.md)
- [Project status](docs/PROJECT_STATUS.md), [remaining requirements](docs/MASTER_REQUIREMENTS_MATRIX.md), and [acceptance evidence](docs/TEST_EVIDENCE.md)

`make verify` runs the software checks, including the private PostgreSQL and
simulated-backend suites. [Verification guide](docs/VERIFYING.md)

Dev.4 fixes the mounted ext4 resize path that prevented authenticated guest
readiness in the dev.3 KVM run. A dedicated-host rerun and independent release
review remain pending. [Dev.3 findings](docs/audits/KVM_QUALIFICATION_2026-11-29.md)
