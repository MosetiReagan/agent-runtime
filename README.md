# Runstead

An open-source runtime for giving AI agents Linux computers backed by
Firecracker microVMs. Create a machine, run commands, move files, and preserve
its filesystem through a CLI, HTTP API, or SDK.

Run a standalone node on your own Linux/KVM host, or add the PostgreSQL-backed
control plane for tenant management and placement across multiple nodes. The
host services and guest agent are written in Go; Python and TypeScript clients
are included.

> **Community release: v0.1.0.** Linux amd64 binaries, Debian/RPM packages and
> Python/TypeScript clients are available from [GitHub Releases](https://github.com/MosetiReagan/runstead/releases).
> Start with a standalone Linux/KVM node and the self-hosted guide. Optional
> hosted, routed and hardening configurations require validation on your own
> deployment. Historical tests and reviews retain their exact artifact scope;
> this release provides no hosted-service SLA. See the
> [release scope and evidence](docs/RELEASE_READINESS.md).

## What you can build

- **Agent execution environments:** provision Linux microVMs with CPU, memory,
  and disk allocations; execute commands with streamed output and exit status.
- **Persistent workspaces:** upload and download files, restart persistent
  machines, grow disks, and create or restore filesystem checkpoints while a
  machine is stopped.
- **Controlled network access:** optionally enable routed IPv4, egress policy,
  source-restricted published ports, traffic limits, and policy logging.
- **Backup and recovery workflows:** optionally encrypt backups, copy them to
  replica storage, and recover a machine on another node after external fencing
  of the source host.
- **Shared infrastructure:** use the optional control plane for organizations,
  roles, quotas, placement, scoped guest access, signed image distribution, and
  metered usage delivery.

Checkpoint and backup recovery restore saved filesystem state. They do not
provide live migration or preserve a running process's memory. Recovery depends
on a usable completed backup and an externally fenced source node.

## How it works

| Component | Responsibility |
| --- | --- |
| API gateway | Runs as a dedicated unprivileged user and exposes the tenant API over a local Unix socket or configured TLS listener. |
| Host supervisor | Authorizes tenants and machine ownership, journals lifecycle operations, and launches Firecracker through Jailer with per-machine identities and cgroup limits. |
| Guest agent | Authenticates guest requests over vsock and handles command execution, file access, and filesystem growth. |
| Optional control plane | Uses PostgreSQL for organizations, quotas, placement, leased jobs, usage, and coordinated recovery. |

A standalone node uses file metadata by default and can optionally use
PostgreSQL. It does not require the control plane. See the
[system architecture](docs/architecture/SYSTEM_ARCHITECTURE.md) and
[security boundaries](docs/security/SECURITY_BOUNDARIES.md).
Hosted operation also needs [database recovery](docs/deployment/CONTROL_PLANE_RECOVERY.md),
[credential rotation](docs/operations/CREDENTIAL_ROTATION.md),
and [profile qualification](docs/QUALIFICATION.md).

## Requirements

To build the binaries, install Git, Make, Bash, and Go 1.25 or later. Use a
complete Go distribution containing `LICENSE` and `PATENTS`; the build bundles
these files as redistribution notices. The build script targets **Linux amd64**.
The recorded verification environment uses Go 1.27.4; see the
[verification guide](docs/VERIFYING.md) for the complete toolchain.
The current community version is **0.1.0**. Artifact-specific qualification
records identify the source, runtime binary and guest image actually tested.

To run microVMs, prepare a dedicated Linux x86-64 host with:

- Usable KVM access, cgroup v2 with delegated CPU/memory/PID controllers, and
  kernel pidfd support.
- Root privileges for the supervisor and dedicated non-root VMM identities.
- Matching, verified Firecracker and Jailer binaries, plus a trusted Linux
  kernel and ext4 root filesystem containing the guest agent.
- Compatible local storage and the host networking tools and `/dev/net/tun`
  access required by the selected deployment profile.

The packaged host service uses systemd 254 or later for its delegated cgroup
layout. Follow the [hardware requirements](docs/deployment/HARDWARE_REQUIREMENTS.md)
before configuring a node. Building successfully or passing `doctor` does not
establish guest boot or workload isolation on a new host.

## Get started

### 1. Build from source

```sh
git clone https://github.com/MosetiReagan/runstead.git
cd runstead
git checkout v0.1.0
make build
./bin/runstead version
```

The build writes `runstead`, `runtime`, `host-agent`, `guest-agent`,
`control-plane`, a legacy `agent-runtime` CLI alias, and Go redistribution notices
under `bin/`. For Debian/RPM packages, reproducible archives, and installation
instructions, see
[installation](docs/deployment/INSTALLATION.md).

For prebuilt binaries, download the archive, `SHA256SUMS`, `SHA256SUMS.asc` and
release public key from [v0.1.0](https://github.com/MosetiReagan/runstead/releases/tag/v0.1.0).
Follow the [download verification and installation steps](docs/deployment/INSTALLATION.md#community-release-downloads).

### 2. Prepare a node

Follow the [self-hosted walkthrough](docs/deployment/SELF_HOSTED.md) to:

1. Qualify the host and prepare verified hypervisor, kernel, and guest artifacts.
2. Configure the supervisor using [host.example.json](configs/host.example.json),
   including storage, capacity, delegated cgroups, and the SHA-256 digest of a
   high-entropy tenant API key.
3. Configure the unprivileged gateway using
   [api.example.json](configs/api.example.json), then start the supervisor and
   gateway services. Grant authorized local callers access to the API socket.

With your existing storage directory and artifact manifest in place, run these
checks under the intended provisioning identity. Replace the example paths
with your configured paths:

```sh
./bin/runstead doctor --json --storage-path /var/lib/agent-runtime
./bin/runstead artifacts verify --manifest /etc/agent-runtime/artifacts.json --json
```

Guest artifacts and API credentials need operator configuration before machines
can start. Optional [networking](docs/architecture/NETWORK_IMPLEMENTATION.md),
[backups](docs/deployment/BACKUP_RESTORE.md), and the
[control plane](docs/deployment/CONTROL_PLANE.md) have separate setup steps.

### 3. Create and use a machine

These commands target a configured standalone node. Set `RUNSTEAD_API_KEY`
to the original tenant token whose digest you configured on the supervisor.
The CLI requires a token of at least 32 characters.

```sh
export RUNSTEAD_API_KEY='replace-with-your-configured-tenant-token'
export RUNSTEAD_URL='unix:///run/agent-runtime/host.sock'

# Create a persistent machine: template, vCPUs, memory in MiB, disk in GiB.
./bin/runstead machines create default 1 512 2
./bin/runstead machines list
```

Use the returned machine ID in place of `MACHINE_ID` below. The `default`
template uses the node's configured guest image.

```sh
./bin/runstead exec MACHINE_ID 'uname -m'
./bin/runstead files upload MACHINE_ID README.md README.md
./bin/runstead files download MACHINE_ID README.md ./guest-readme.md

# Checkpoints require a stopped machine.
./bin/runstead machines stop MACHINE_ID
./bin/runstead checkpoints create MACHINE_ID
./bin/runstead machines start MACHINE_ID

# Delete the example machine when finished; this removes its active disk.
./bin/runstead machines delete MACHINE_ID
```

Execution streams output and returns the guest command's exit status. File
uploads and downloads are limited to 8 MiB; downloads refuse to overwrite an
existing local file. Remote API endpoints require HTTPS, with HTTP allowed only
for loopback development proxies. Hosted lifecycle requests are asynchronous;
check their operation results as described in the
[control-plane guide](docs/deployment/CONTROL_PLANE.md).

## SDKs

### Python (`runstead`)

The Python client requires Python 3.10 or later. Install it from this checkout
in a virtual environment:

```sh
python3 -m venv .venv
. .venv/bin/activate
python -m pip install ./sdk/python
```

With the same tenant token exported, this example uses the standalone node's
default Unix socket:

```python
from runstead import Client

client = Client()
machine = client.machines.create(
    template="default",
    resources={"cpu": 1, "memory_mb": 512, "disk_gb": 2},
    persistence=True,
)
try:
    machine.wait_for_state("RUNNING")
    print(machine.exec("uname -m").stdout)
    machine.upload("hello.txt", b"Hello from an agent workspace!\n")
    print(machine.download("hello.txt").decode())
finally:
    machine.destroy()
```

Pass `base_url` explicitly to `Client` when using a different Unix socket or an
HTTPS API. See the [Python SDK](sdk/python) and
[checkpoint workflow example](examples/python_workflow.py) for more operations.

### TypeScript (`@runstead/client`)

Build the included client from the repository root:

```sh
npm --prefix sdk/typescript ci --ignore-scripts
npm --prefix sdk/typescript run build
```

The [TypeScript SDK](sdk/typescript) exports `Client` from `dist/index.js` and
uses HTTP/HTTPS with `fetch`. Configure an HTTPS gateway or control-plane
endpoint, or a loopback development proxy; this client does not use the local
Unix socket directly. The verification environment uses Node.js 24.

## Development and verification

For Go and Python tests plus Go vet:

```sh
make test vet
```

For the complete software verification suite, first install the dependencies in
the [verification guide](docs/VERIFYING.md), then run:

```sh
make verify
```

The suite checks Go race tests, Python packaging, TypeScript compilation, a
simulated CLI/SDK workflow, private PostgreSQL integration, dependency scans,
package/reproducibility checks, and documentation links. Logs are written to
`.artifacts/verification/`. Missing hardware is reported separately as
`BLOCKED_INFRASTRUCTURE`; simulated tests do not qualify Firecracker or host
isolation. Real KVM tests require the explicit opt-in procedure in the
[qualified-host test plan](docs/audits/NEXT_INFRASTRUCTURE_TEST_PLAN.md).

## Qualification and release status

The November 29, 2026 qualification records cover the dev.5.2 runtime with the
signed dev.4 guest:

- [Single-node KVM qualification](docs/audits/KVM_QUALIFICATION_DEV5_2026-11-29.md):
  guest boot, lifecycle, execution, file transfer, persistent restart, disk
  growth, networking, and cleanup.
- [Two-node hosted workflow](docs/audits/KVM_TWO_NODE_2026-11-29.md): placement,
  tenant isolation, hosted access, metering, and off-host backup restore.
- [Fenced recovery](docs/audits/FENCED_RECOVERY_2026-11-29.md): direct private TLS,
  verified encrypted backup transfer, and recovery of the same machine ID after
  the source host was externally stopped.

Both KVM hosts were in one availability zone. Cross-zone disaster recovery and
production availability are unqualified. Dev.7 added measured local HTTP/SQL,
backlog and guest-concurrency references; these are not production SLOs.
Earlier failed runs remain in the repository as historical
evidence. See [project status](docs/PROJECT_STATUS.md),
[test evidence](docs/TEST_EVIDENCE.md), and
[release readiness](docs/RELEASE_READINESS.md) for scope and outstanding gates.

The dev.6 local profile also passed for the exact host-agent artifact built from
`1d00750`; this used a network-disabled profile and same-host test replica. See
[its evidence record](docs/audits/evidence/dev6-local-20261130-1d00750/README.md).
It does not extend routed or hosted results to that artifact.

The later exact `7532ae8` dev.7 host artifact passed local KVM qualification,
41 lifecycle measurements, resource/recovery probes and concurrency 1/2/4
reference budgets. [Evidence](docs/audits/evidence/dev7-local-20261201-7532ae8/README.md).
The v0.1.0 release includes its own software, installation and local-profile
verification report as a downloadable asset. Guest images and hypervisor
binaries are operator-supplied; the host package does not install a trusted image.

## Compatibility and naming

Runstead was previously named Agent Computer Runtime. New builds use the
`runstead` CLI, the `runstead` Python package, the `@runstead/client` TypeScript
package, and the Go module `github.com/MosetiReagan/runstead`.

Existing `agent-runtime` CLI calls, `agent_runtime` Python imports, and
`AGENT_RUNTIME_*` credential/endpoint/signing settings remain supported. The
corresponding `RUNSTEAD_*` settings take precedence. Existing systemd unit
names, service accounts, configuration and data paths, metrics, and signed-data
identifiers retain their original names for compatibility. Historical reports
refer to the exact pre-rename artifacts they tested; new builds require their
own artifact verification and deployment acceptance.
[Naming and migration details](docs/RENAMING.md)

## Documentation

| Topic | Guide |
| --- | --- |
| API and commands | [API reference](docs/api/API_REFERENCE.md), [OpenAPI](docs/api/openapi.json), [CLI](docs/api/RUNTIME_CLI.md) |
| Deployment | [Self-hosted node](docs/deployment/SELF_HOSTED.md), [control plane](docs/deployment/CONTROL_PLANE.md), [upgrades and rollback](docs/deployment/UPGRADE.md) |
| Images and storage | [Guest image inputs](images/base/README.md), [artifact qualification](docs/deployment/ARTIFACT_QUALIFICATION.md), [backup and restore](docs/deployment/BACKUP_RESTORE.md) |
| Design | [Architecture](docs/architecture/SYSTEM_ARCHITECTURE.md), [lifecycle](docs/architecture/MACHINE_LIFECYCLE.md), [networking](docs/architecture/NETWORK_IMPLEMENTATION.md) |
| Security | [Threat model](docs/security/THREAT_MODEL.md), [security boundaries](docs/security/SECURITY_BOUNDARIES.md), [reporting policy](SECURITY.md) |

## Contributing

Contributions to code, documentation, tests, and reproducible qualification
reports are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) and the
[project status](docs/PROJECT_STATUS.md) before starting. Keep changes focused,
run the relevant checks, and include actual results and limitations in your
pull request. Report ordinary bugs through the repository's issue tracker with
reproduction steps, tool versions, and sanitized logs.

For security-sensitive findings, read [SECURITY.md](SECURITY.md) first. Private
vulnerability reporting is enabled; no response SLA is declared. Do not post
secrets or exploit details in public issues.

## License

Licensed under the [Apache License 2.0](LICENSE). Guest images, kernels,
Firecracker, and other bundled components retain their own licenses and
redistribution requirements. Builds include Go redistribution notices; release
archives also include an SPDX package inventory.
