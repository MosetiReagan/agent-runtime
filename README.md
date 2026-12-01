# Runstead

**Self-hosted microVM infrastructure for agent workloads.**

Runstead manages Linux guest machines backed by Firecracker on
operator-managed KVM hosts. An agent can use a machine as a task environment
or persistent workspace, accessing it through the command-line client, HTTP
API, Python SDK, or TypeScript SDK.

Run a standalone node for local execution. Add the optional PostgreSQL control
plane to coordinate tenant access and placement across multiple compute nodes.

## Runtime capabilities

- **Machine lifecycle and capacity:** allocate CPU, memory, and disk; start,
  stop, inspect, resize disks, and delete machines.
- **Execution and file exchange:** run guest commands with streamed output and
  exit status; upload and download files through the tenant API.
- **Workspace persistence:** preserve disks across restarts and create or
  restore filesystem checkpoints while a machine is stopped.
- **Deployment options:** configure routed IPv4 networking, encrypted backups,
  signed image distribution, and multi-node management through the control plane.
- **Operations:** inspect request and machine metrics; verify software and
  qualify the exact host and artifact set used by a deployment.

Checkpoints and backups preserve filesystem state. They do not live-migrate a
running process or its memory. Cross-node recovery requires an available backup
and external fencing of the source host.

## Deployment models

| Topology | Components | Operating scope |
| --- | --- | --- |
| Standalone node | API gateway, host supervisor, Firecracker/Jailer, guest agent | Run machines on one self-hosted Linux/KVM host. Local file metadata is the default; PostgreSQL metadata is optional. |
| Multi-node deployment | Standalone node components plus the PostgreSQL control plane | Add organizations, roles, quotas, placement, leased jobs, usage delivery, and coordinated recovery across nodes. |

Both topologies are self-hosted. Networking, backup, image distribution, and
recovery are optional and require deployment-specific configuration and validation.

## Architecture

The request path separates tenant-facing API access from host-level VM
management:

~~~mermaid
flowchart LR
    Client["Tenant CLI or SDK"]
    Gateway["Node API gateway<br/>unprivileged"]
    Supervisor["Host supervisor<br/>host-level authority"]
    Jailer["Jailer + Firecracker"]
    Guest["Linux microVM<br/>guest agent"]
    Control["Optional control-plane service"]
    Database[("PostgreSQL")]
    Worker["Compute node hosted worker"]

    Client -->|standalone requests| Gateway
    Gateway --> Supervisor
    Client -->|hosted requests| Control
    Control <--> Database
    Worker -->|outbound HTTPS: poll jobs and report state| Control
    Control -->|HTTPS guest relay with scoped capability| Gateway
    Supervisor --> Jailer --> Guest
~~~

In standalone mode, tenant requests pass through the unprivileged node API
gateway to the supervisor over a protected Unix socket. The gateway is a
reverse proxy; the supervisor authenticates tenant keys, checks machine
ownership, records lifecycle operations, and enforces host policy.

In a multi-node deployment, tenant API requests go to the control-plane service,
which stores organization, quota, and placement state in PostgreSQL. Compute
nodes make outbound HTTPS requests to poll jobs and report state. Hosted guest
operations are relayed to the enrolled node gateway over HTTPS; the supervisor
verifies the short-lived, scoped capability before dispatching work to a guest.
The supervisor starts Firecracker through Jailer with per-machine identities
and resource limits. The guest agent handles authenticated execution and file
operations over vsock.

## Security and trust boundaries

Runstead is designed to run on a host controlled by the operator. The host
administrator, Linux kernel, supervisor configuration, and artifact trust
keys are trusted parts of the system. The supervisor has host-level authority;
the gateway runs as a separate unprivileged service.

Firecracker, Jailer, the guest kernel, and guest root filesystem are supplied
and verified by the operator. Guest commands run as root inside the microVM
unless a restricted workload identity is configured. Guest networking is
disabled unless the operator configures the routed networking backend.

A microVM is an isolation layer, not a guarantee against every hypervisor,
kernel, or host compromise. Software tests and preflight checks do not qualify
a host or prove workload isolation. Review the [threat model](docs/security/THREAT_MODEL.md),
[security boundaries](docs/security/SECURITY_BOUNDARIES.md), and
[known limitations](docs/KNOWN_LIMITATIONS.md) before running untrusted
workloads or important data.

## Requirements

Building from source requires Go 1.25 or later, Git, Bash, and Make. Use a
complete Go distribution that includes LICENSE and PATENTS so the build can
collect redistribution notices. The build produces Linux amd64 binaries.

Running machines requires a Linux x86-64 host with usable KVM, cgroup v2,
kernel pidfd support, and compatible host services. The packaged systemd
service requires systemd 254 or later. Routed networking additionally
requires host networking tools and access to /dev/net/tun.

Runstead does not bundle or automatically trust guest images. Operators
provide the matching Firecracker/Jailer binaries, kernel, and guest root
filesystem, then qualify the exact host and artifact set they intend to operate.

## Build and create a machine

Build the binaries:

    git clone https://github.com/MosetiReagan/runstead.git
    cd runstead
    make build
    ./bin/runstead version

A source build does not install services or prepare a KVM host. Follow the
[hardware requirements](docs/deployment/HARDWARE_REQUIREMENTS.md), the
[installation guide](docs/deployment/INSTALLATION.md), and the
[self-hosted deployment walkthrough](docs/deployment/SELF_HOSTED.md) before
creating machines. The [guest image guide](images/base/README.md) describes
the image inputs.

After the node is configured and running, provide RUNSTEAD_API_KEY through a
secret manager or another protected environment. It must be the tenant key
configured on the host and contain at least 32 characters. The CLI uses the
local Unix socket by default; remote API endpoints require HTTPS.

    ./bin/runstead machines create default 1 512 2
    ./bin/runstead machines list
    ./bin/runstead exec MACHINE_ID uname -a

The create command returns a machine ID. Substitute that ID in later
commands. The default template uses the guest image configured on the node.
See the [CLI reference](docs/api/RUNTIME_CLI.md) for file transfer,
checkpoints, backups, and other operations.

## Interfaces

| Interface | Reference |
| --- | --- |
| Command-line client | [CLI reference](docs/api/RUNTIME_CLI.md) |
| HTTP API | [API reference](docs/api/API_REFERENCE.md) · [OpenAPI schema](docs/api/openapi.json) |
| Python SDK | [SDK guide](sdk/python/README.md) |
| TypeScript SDK | [SDK guide](sdk/typescript/README.md) |

## Operations and verification

Run core tests and static analysis with:

    make test vet

Run the broader software, SDK, packaging, and security checks with:

    make verify

See the [verification guide](docs/VERIFYING.md) for prerequisites and test
scope. Software verification is separate from qualification on the target
host.

For deployment procedures, monitoring, backup and recovery, networking, and
credential rotation, use the [documentation index](docs/README.md).

## Release status

Runstead 0.1.0 is an early community release. Interfaces and deployment
configuration may change before 1.0. Runstead does not provide a managed
service, commercial support, or a published service-level agreement.

## License

Runstead is open-source software licensed under the [Apache License 2.0](LICENSE). Guest images,
kernels, Firecracker, and other third-party components have separate license
and redistribution terms; see [distribution licensing](docs/DISTRIBUTION_LICENSING.md).
