# Runstead

**Self-hosted infrastructure for running AI agents in Firecracker microVMs.**

Runstead gives agent workloads their own Linux machines on infrastructure you
operate. It manages the work around the virtual machine: provisioning resources,
running commands, exchanging files, preserving workspaces, and recovering saved
disk state. Applications use a command-line client, HTTP API, Python SDK, or
TypeScript SDK instead of managing Firecracker processes directly.

Start with a standalone Linux/KVM node. Add the optional PostgreSQL control plane
when you need organizations, quotas, and machine placement across multiple nodes.
Both deployment models are self-hosted.

[Documentation](docs/README.md) · [Installation](docs/deployment/INSTALLATION.md) ·
[API reference](docs/api/API_REFERENCE.md) · [Contributing](CONTRIBUTING.md) ·
[Security](SECURITY.md)

> Runstead 0.1.0 is an early community release. The multi-node control plane is
> experimental, and interfaces may change before 1.0. Review the
> [known limitations](docs/KNOWN_LIMITATIONS.md) when evaluating a deployment.

## What Runstead provides

- **An execution environment for each workload.** Create Linux microVMs with
  explicit CPU, memory, and disk allocations. Start, stop, restart, inspect, and
  delete machines through the API.
- **Commands and files through the same client.** Execute guest commands, stream
  output, inspect exit status, and upload or download files without configuring
  SSH inside each guest.
- **Workspaces that survive a stop.** Keep a machine's disk between sessions,
  grow its disk allocation, and create or restore filesystem checkpoints while
  it is stopped.
- **Optional fleet coordination.** Add tenant organizations, roles, quotas,
  node placement, leased lifecycle jobs, and usage delivery through the
  PostgreSQL control plane.
- **Operator-controlled deployment.** Choose and verify the hypervisor, kernel,
  and guest image. Configure routed networking, encrypted backups, and signed
  image distribution for the deployment that needs them.

Typical uses include executing agent-generated commands, running automation jobs
in separate guests, and retaining a working directory across agent sessions.
Runstead supplies the execution infrastructure; your application supplies the
agent, model integration, and workload software.

## Deployment options

| | Standalone node | Multi-node deployment |
| --- | --- | --- |
| Use it for | Running machines on one Linux/KVM host | Coordinating tenant workloads across compute nodes |
| Services | Node API gateway, host supervisor, Firecracker/Jailer, and guest agent | The same node services, plus the control-plane service and PostgreSQL |
| Metadata | Local files by default; node PostgreSQL metadata is optional | PostgreSQL for organizations, quotas, placement, and lifecycle jobs, plus each node's runtime metadata |
| Client access | Local Unix socket | Control-plane HTTPS API |
| Setup | [Self-hosted node guide](docs/deployment/SELF_HOSTED.md) | [Experimental control-plane guide](docs/deployment/CONTROL_PLANE.md) |

A standalone node does not need the control plane or a database. In a multi-node
deployment, compute nodes poll lifecycle jobs over outbound HTTPS. Guest execution
and file access also require an HTTPS route from the control plane to the enrolled
node gateway; the deployment is not an outbound-only network topology.

## Get started

### 1. Install the runtime

Use the [installation guide](docs/deployment/INSTALLATION.md) for signed release
downloads, signature verification, and package installation. To build from source:

```sh
git clone https://github.com/MosetiReagan/runstead.git
cd runstead
make build
./bin/runstead version
```

Building requires **Go 1.25 or later**, Git, Bash, and Make. Use a complete Go
distribution containing `LICENSE` and `PATENTS`; the build collects these for
redistribution notices. Binaries target **Linux amd64**. To reproduce a release,
check out its version tag and use the toolchain specified in the installation
guide.

### 2. Prepare a compute node

Running machines requires a **Linux x86-64 host with usable KVM**, cgroup v2, and
kernel pidfd support. The packaged services require **systemd 254 or later**.
See the [hardware requirements](docs/deployment/HARDWARE_REQUIREMENTS.md) before
selecting a host.

Follow the [self-hosted deployment guide](docs/deployment/SELF_HOSTED.md) to:

1. Supply a verified, matching Firecracker/Jailer pair, a guest kernel, and a
   guest root filesystem containing Runstead's guest agent.
2. Configure trusted artifacts, storage, capacity, cgroup delegation, and tenant
   credentials on the node.
3. Run the host preflight checks and start the supervisor and API gateway.

A source build or SDK installation does not prepare a host or supply a ready-to-run
guest image. The [guest image guide](images/base/README.md) describes the image
inputs and guest service configuration.

### 3. Create a machine and run a command

The following example uses a configured **standalone node** with the `default`
template. Run it on that node as a user permitted to access the API socket,
normally through the `agent-runtime-api` group. Make the node's tenant token
available as `RUNSTEAD_API_KEY` through protected runtime configuration. There is
no built-in default token; do not put credentials in source code.

Install the Python SDK from the repository root using Python 3.10 or later:

```sh
python3 -m venv .venv
. .venv/bin/activate
python -m pip install ./sdk/python
```

Create a machine, wait for the guest to be ready, run a command, and remove the
machine when finished:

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
    result = machine.exec("uname -m")
    print(result.stdout, end="")
    if result.exit_code != 0:
        raise RuntimeError(result.stderr)
finally:
    machine.destroy()
```

`Client()` reads `RUNSTEAD_API_KEY` and connects to
`unix:///run/agent-runtime/host.sock`. The `default` template uses the guest image
configured on the node. This example deletes the machine and its disk; to retain
a workspace, stop the machine and keep its ID instead of destroying it.

For a multi-node deployment, pass the control-plane origin explicitly, for
example `Client(base_url="https://control.example.org")`, and use an organization
tenant token. Do not append `/v1`; the SDK adds the API prefix. Guest operations
also require the node gateway and relay keys described in the
[control-plane setup](docs/deployment/CONTROL_PLANE.md#hosted-guest-access).

### Other interfaces

| Interface | Use it for | Reference |
| --- | --- | --- |
| `runstead` CLI | Interactive machine administration and operator workflows | [CLI reference](docs/api/RUNTIME_CLI.md) |
| HTTP API | Direct application integrations | [API reference](docs/api/API_REFERENCE.md) · [OpenAPI](docs/api/openapi.json) |
| Python SDK | Python applications and local Unix-socket access | [Python guide](sdk/python/README.md) |
| TypeScript SDK | Node.js applications using an HTTPS API | [TypeScript guide](sdk/typescript/README.md) |

## Architecture

Runstead separates tenant API access, host supervision, and guest execution.
Standalone and multi-node deployments use the same compute-node runtime.

```mermaid
flowchart LR
    Client["CLI / SDK / HTTP client"]
    Control["Optional control-plane service"]
    Database[("PostgreSQL")]

    subgraph Node["Compute node"]
        Gateway["Unprivileged API gateway"]
        Supervisor["Host supervisor<br/>includes hosted worker"]
        VMM["Jailer + Firecracker"]
        Guest["Linux microVM<br/>guest agent"]
        Gateway -->|protected Unix socket| Supervisor
        Supervisor --> VMM --> Guest
    end

    Client -->|standalone: local Unix socket| Gateway
    Client -->|multi-node: HTTPS| Control
    Control <--> Database
    Supervisor -->|HTTPS: poll jobs and report state| Control
    Control -->|HTTPS: scoped guest relay| Gateway
```

**On a standalone node**, the unprivileged gateway forwards requests over a
protected Unix socket. The supervisor authenticates the tenant, checks machine
ownership, records lifecycle intent, and applies host policy before changing
resources. It launches Firecracker through Jailer with per-machine identities
and cgroup limits. The guest agent handles authenticated command and file
operations over vsock.

**Across multiple nodes**, the control plane authorizes tenant requests, stores
coordination state in PostgreSQL, and places lifecycle jobs on the selected node.
The hosted worker runs inside the supervisor process and polls for work. Guest
operations take a separate path: the control plane relays them to the node gateway
with a short-lived, request-scoped capability that the supervisor verifies.

The packaged node gateway's TCP/TLS listener is for hosted relay traffic. To
expose a standalone tenant API remotely, an operator must provide an appropriate
authenticated HTTPS proxy to its local socket.

See the [system architecture](docs/architecture/SYSTEM_ARCHITECTURE.md),
[machine lifecycle](docs/architecture/MACHINE_LIFECYCLE.md), and
[host/guest protocol](docs/architecture/HOST_GUEST_PROTOCOL.md) for details.

## Security and operating boundaries

Runstead assumes an operator-controlled host. The host administrator, Linux
kernel, supervisor, configuration, and artifact trust keys are trusted parts of
the system. The supervisor has host-level authority; the tenant-facing gateway
runs as a separate unprivileged service.

- **Artifact trust is explicit.** Operators supply and verify Firecracker,
  Jailer, the guest kernel, and guest filesystem before admitting workloads.
- **Guest policy needs configuration.** Commands run as root inside the microVM
  unless a restricted workload identity is configured. Guest networking is
  disabled unless the routed networking backend is configured.
- **Persistence is disk-based.** Checkpoints and backups preserve filesystem
  state, not running process memory. Creating or restoring checkpoints and
  backups requires a stopped machine. Cross-node recovery needs a usable backup
  and external fencing of the source host; writes after the last backup can be
  lost.
- **Qualification belongs to the deployment.** Software tests and preflight
  checks do not prove workload isolation or qualify a host. Validate the exact
  hardware, artifacts, network, and configuration you intend to operate.

Review the [threat model](docs/security/THREAT_MODEL.md),
[security boundaries](docs/security/SECURITY_BOUNDARIES.md), and
[qualification guide](docs/QUALIFICATION.md). Report vulnerabilities through the
[security policy](SECURITY.md).

## Documentation

| Task | Guide |
| --- | --- |
| Install and configure a node | [Installation](docs/deployment/INSTALLATION.md) · [Self-hosted deployment](docs/deployment/SELF_HOSTED.md) |
| Add organizations and compute nodes | [Experimental control plane](docs/deployment/CONTROL_PLANE.md) |
| Configure guest networking | [Routed networking](docs/architecture/NETWORK_IMPLEMENTATION.md) · [Network policies](docs/security/NETWORK_POLICIES.md) |
| Protect and recover workspaces | [Backup and restore](docs/deployment/BACKUP_RESTORE.md) · [Control-plane recovery](docs/deployment/CONTROL_PLANE_RECOVERY.md) |
| Operate and upgrade a deployment | [Monitoring](docs/operations/MONITORING.md) · [Troubleshooting](docs/operations/TROUBLESHOOTING.md) · [Upgrades](docs/deployment/UPGRADE.md) |
| Find all guides and references | [Documentation index](docs/README.md) |

## Development and contribution

Run the core tests and static analysis from the repository root:

```sh
make test vet
```

For the broader software, SDK, packaging, and security verification suite:

```sh
make verify
```

The [verification guide](docs/VERIFYING.md) lists prerequisites and distinguishes
software checks from Firecracker/KVM qualification. See
[CONTRIBUTING.md](CONTRIBUTING.md) for contribution guidelines and
[CHANGELOG.md](CHANGELOG.md) for release history.

Runstead is community maintained. It does not provide a managed service,
commercial support, or an availability or response-time SLA.

## License

Runstead is licensed under the [Apache License 2.0](LICENSE). Firecracker, guest
kernels, images, and other third-party components have their own licensing and
redistribution requirements. See [distribution licensing](docs/DISTRIBUTION_LICENSING.md).
