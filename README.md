# Runstead

**Run Linux workloads for AI agents in Firecracker microVMs.**

Runstead is a self-hosted runtime for creating Linux machines on your own KVM
hosts. Give each task a separate guest environment, run commands, move files,
and preserve work between sessions. Use the command-line interface, HTTP API,
Python SDK, or TypeScript SDK.

Run a single node on its own, or add the PostgreSQL-backed control plane for
tenant management and placement across multiple nodes.

## What Runstead provides

- **Machine lifecycle:** create, inspect, start, stop, resize, and delete guest
  machines with configured CPU, memory, and disk.
- **Agent interaction:** execute commands with streamed output and transfer
  files into and out of a guest.
- **Persistent state:** restart a workspace and create or restore filesystem
  checkpoints while the machine is stopped.
- **Optional deployment features:** routed networking, encrypted backups, and
  multi-node control-plane workflows.

The control plane and optional deployment features require additional setup.
They are not enabled by a source build.

## Build from source

The build produces Linux amd64 binaries under the bin directory. You need Go
1.25 or later, Git, Bash, and Make. Use a complete Go distribution that includes
LICENSE and PATENTS so the build can collect redistribution notices.

    git clone https://github.com/MosetiReagan/runstead.git
    cd runstead
    make build
    ./bin/runstead version

Building the binaries does not install services or prepare a machine host.

## Run a node

Running guest machines requires a Linux x86-64 host with usable KVM, cgroup v2,
kernel pidfd support, and compatible host services. The packaged systemd service
requires systemd 254 or later. You must supply and verify the matching
Firecracker and Jailer binaries, guest kernel, and guest root filesystem.

Start with the [hardware requirements](docs/deployment/HARDWARE_REQUIREMENTS.md),
then follow the [installation guide](docs/deployment/INSTALLATION.md) and
[self-hosted deployment walkthrough](docs/deployment/SELF_HOSTED.md). The
[guest image guide](images/base/README.md) explains the image inputs.

After configuring and starting a node, provide RUNSTEAD_API_KEY through your
secret manager or another protected environment. It must be the tenant key
configured on the host and contain at least 32 characters. The CLI uses the
local Unix socket by default; remote API endpoints require HTTPS.

    ./bin/runstead machines create default 1 512 2
    ./bin/runstead machines list
    ./bin/runstead exec MACHINE_ID uname -a

The create command returns the machine ID. Use that ID for later commands.
The default template uses the guest image configured on the node. See the
[CLI reference](docs/api/RUNTIME_CLI.md) for checkpoints, file transfer, backups,
and other commands.

## Interfaces

| Interface | Documentation |
| --- | --- |
| Command-line client | [CLI reference](docs/api/RUNTIME_CLI.md) |
| HTTP API | [API reference](docs/api/API_REFERENCE.md) and [OpenAPI schema](docs/api/openapi.json) |
| Python SDK | [Package guide](sdk/python/README.md) |
| TypeScript SDK | [Package guide](sdk/typescript/README.md) |

## Project status and security

Runstead 0.1.0 is an early community release. Interfaces and deployment
configuration may change before 1.0. Runstead is software for self-hosting; it
is not a managed service and has no published service-level agreement.

A successful build or software test does not qualify a host or establish
workload isolation. Review the [known limitations](docs/KNOWN_LIMITATIONS.md),
[threat model](docs/security/THREAT_MODEL.md), and
[security boundaries](docs/security/SECURITY_BOUNDARIES.md) before using
Runstead with untrusted workloads or important data. Report vulnerabilities
using the process in [SECURITY.md](SECURITY.md).

## Development

Run the Go and Python tests and Go static analysis with:

    make test vet

Run the broader software, SDK, packaging, and security checks with:

    make verify

See [docs/VERIFYING.md](docs/VERIFYING.md) for prerequisites and the scope of
those checks. Software verification is separate from host qualification.

## Documentation

Browse the [documentation index](docs/README.md) for deployment, API,
architecture, operations, and security guides.

## License

Runstead is licensed under the [Apache License 2.0](LICENSE). Guest images,
kernels, Firecracker, and other third-party components have separate license
and redistribution terms; see [distribution licensing](docs/DISTRIBUTION_LICENSING.md).
