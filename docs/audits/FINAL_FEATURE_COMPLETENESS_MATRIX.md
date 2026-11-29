# Final feature completeness matrix

This capability inventory is a historical source-coverage baseline at revision
`926381b`. Later single-node and two-node runtime evidence is recorded in the
[fenced recovery report](FENCED_RECOVERY_2026-11-29.md) and the
[release acceptance matrix](../MASTER_REQUIREMENTS_MATRIX.md). Older
`IMPLEMENTED_UNVERIFIED` and `BLOCKED_INFRASTRUCTURE` labels below describe
the baseline at that point in time; they do not supersede later qualification.

## A Core runtime

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| A1 | Initialization and local capacity | VERIFIED_IMPLEMENTED | File-backed engine and node config validated through private Unix and PostgreSQL fixtures |
| A2 | Create, configure, and replay a machine | VERIFIED_IMPLEMENTED | Failed replay keeps the original identity and error. Changed requests conflict. |
| A3 | Start, stop, restart and delete journal | VERIFIED_IMPLEMENTED | Journal exercised by the restart replay case and SDK/CLI lifecycle |
| A4 | Transitions and metered runtime | VERIFIED_IMPLEMENTED | Transition table, readiness ordering and reported usage covered by unit and PostgreSQL tests |
| A5 | Concurrent operations and allocation | IMPLEMENTED_UNVERIFIED | Keyed locks and serialized local admission exist. Multi-node quota cases run in PostgreSQL. |
| A6 | Failure recovery, reconcile and clean up | VERIFIED_IMPLEMENTED | Interrupted cleanup remains journaled and reconciles to the stopped state |
| A7 | Live disk allocation accounting | IMPLEMENTED_UNVERIFIED | Engine.ResizeDisk reserves before applying |
| A8 | Development/test SDK workflow | VERIFIED_IMPLEMENTED | SDK/CLI fixture exercises create, inspect, exec, streaming, files, restore, retention and cleanup |

## B Virtualization backend

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| B1 | Backend abstraction and Firecracker dispatch | IMPLEMENTED_UNVERIFIED | internal/virtualization/backend.go and internal/node/run.go |
| B2 | Firecracker configuration generation and validation | VERIFIED_IMPLEMENTED | Generated ordered VMM requests, read-only bootstrap and Jailer limits verified with an HTTP double |
| B3 | Verified kernel, disk and bootstrap attachment | IMPLEMENTED_UNVERIFIED | firecracker.Start stages files and issues drive configuration |
| B4 | Process monitoring and authenticated recovery | IMPLEMENTED_UNVERIFIED | Linux pidfd identity verified using a controlled process. Guest adoption uses authenticated readiness. |
| B5 | Shutdown, termination and VMM failure path | IMPLEMENTED_UNVERIFIED | Pidfd termination verified against a controlled process. Real guest shutdown is unqualified. |
| B6 | Controlled process and fake VMM API unit tests | VERIFIED_IMPLEMENTED | Ordered fake API requests, rejected configuration and a controlled process receipt |
| B7 | Real KVM, Jailer and Firecracker boot | BLOCKED_INFRASTRUCTURE | requires a qualified Linux host |

## C Host agent

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| C1 | Node enrollment, unique credentials, heartbeat and reports | IMPLEMENTED_UNVERIFIED | hosted worker posts to the backed internal API |
| C2 | Local communication and privileged separation | VERIFIED_IMPLEMENTED | Private Unix API and component tests for the gateway's local and hosted header boundaries |
| C3 | Supervision, attachment and consumption accounting | IMPLEMENTED_UNVERIFIED | node wiring to engine, backend, fleet metrics and worker |
| C4 | Restart recovery and orphan disposition | IMPLEMENTED_UNVERIFIED | Lifecycle cleanup retries and process identity tests passed. Live adoption needs a qualified guest. |
| C5 | Config validation and credential separation | VERIFIED_IMPLEMENTED | Config rejects cross-tenant digest aliasing. Normalized mappings tested. |
| C6 | Host agent and gateway component verification | VERIFIED_IMPLEMENTED | Node config and gateway components exercise validation, route denial and credential forwarding |

## D Guest agent

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| D1 | Initialization and identity selection | IMPLEMENTED_UNVERIFIED | cmd/guest-agent reads bootstrap, configures disk/network and opens vsock |
| D2 | Rotating credentials and protocol window | VERIFIED_IMPLEMENTED | pkg/protocol/credentials_test.go exercises rotation |
| D3 | Health and version enforcement | IMPLEMENTED_UNVERIFIED | Guest.ServeHTTP authenticates and checks protocol before routing |
| D4 | Command execution and bounded output/streaming | VERIFIED_IMPLEMENTED | Real guest handler executes fixture commands and preserves split UTF-8 in NDJSON |
| D5 | Cancellation, timeouts and process groups | VERIFIED_IMPLEMENTED | Guest worker cancellation and timeout observed through the SDK fixture |
| D6 | Upload, download, listing and deletion | VERIFIED_IMPLEMENTED | Actual descriptor-relative guest handlers exercised by the SDK fixture |
| D7 | Graceful shutdown | IMPLEMENTED_UNVERIFIED | authorized guest poweroff route |
| D8 | Test actual guest HTTP handlers without KVM | VERIFIED_IMPLEMENTED | Development/test Unix fixture invokes production guest handlers with bounded commands |
| D9 | Guest startup and commands over real virtio-vsock | BLOCKED_INFRASTRUCTURE | requires real guest boot |

## E Storage engine

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| E1 | Base image staging, disk creation and attachment | IMPLEMENTED_UNVERIFIED | signed inputs, raw ext4, reflink or sparse copy |
| E2 | Persistent and nonpersistent storage semantics | VERIFIED_IMPLEMENTED | Persistent marker survives stop/start. Opt-in disposable disk does not. |
| E3 | Disk quotas, reservations and grow | IMPLEMENTED_UNVERIFIED | node and hosted disk admission with guest resize |
| E4 | Stopped filesystem checkpoints, metadata, integrity and restore | VERIFIED_IMPLEMENTED | Temporary disk checksum, restore and corrupted-copy rejection tested |
| E5 | Encrypted backups, expiry, replica and restore | VERIFIED_IMPLEMENTED | Encrypted replica, key rotation and rejection of modified content tested in a scratch filesystem |
| E6 | Tenant-controlled checkpoint deletion | VERIFIED_IMPLEMENTED | Stopped-machine deletion exercised by storage tests and CLI, with durable metadata withdrawal |
| E7 | Tenant-scoped storage and machine disk deletion | VERIFIED_IMPLEMENTED | Tenant denial and destruction cleanup verified with a simulated backend; physical disk cleanup remains a host gate |
| E8 | Storage behavior and corruption regression tests | VERIFIED_IMPLEMENTED | Actual scratch filesystem tests cover checkpoint integrity, replica and restore |
| E9 | Live block and filesystem growth, real persistence and capacity | BLOCKED_INFRASTRUCTURE | requires a real guest and qualified filesystem |

## F Networking engine

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| F1 | TAP, namespaces, veth, NAT integration | IMPLEMENTED_UNVERIFIED | Manager.Prepare records a plan and applies networking steps |
| F2 | Default deny, CIDRs, metadata and management exclusions | VERIFIED_IMPLEMENTED | Generated namespace and host rules contain protected ranges before any link enables |
| F3 | Resolver policy and bandwidth bounds | VERIFIED_IMPLEMENTED | Resolver validation and VMM rate configuration exercised without kernel changes |
| F4 | Port publication generator and validation | VERIFIED_IMPLEMENTED | internal/networking/publish_test.go tests emitted rules |
| F5 | Plan persistence, lease ownership and cleanup | IMPLEMENTED_UNVERIFIED | Manager tracks slots and removes owned objects |
| F6 | Configuration and privileged operations separation | VERIFIED_IMPLEMENTED | Command runner boundary tests firewall failure before forwarding. Kernel cleanup remains a host check. |
| F7 | Actual network isolation and policy enforcement | BLOCKED_INFRASTRUCTURE | requires namespaces, kernel network privileges and a real guest |

## G Security

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| G1 | Local tenant authentication and resource ownership | VERIFIED_IMPLEMENTED | API authentication and foreign resource denial tested over a private Unix socket |
| G2 | Hosted user, organization, role and expiring key checks | VERIFIED_IMPLEMENTED | User/member role, expiration configuration and revocation tested against PostgreSQL |
| G3 | Signed relay scopes and replay checks | VERIFIED_IMPLEMENTED | internal/relay/relay_test.go verifies signed request binding |
| G4 | Credential injection, config validation and sensitive data handling | IMPLEMENTED_UNVERIFIED | Bootstrap credentials and protected key files trace to their consumers. Digest aliasing is rejected. |
| G5 | Narrow privilege boundary and scoped requests | VERIFIED_IMPLEMENTED | Gateway component exercises local credential separation, relay authorization and lifecycle route denial |
| G6 | Jailer configuration and normal seccomp path | IMPLEMENTED_UNVERIFIED | fixed arguments, identity separation, resource controls |
| G7 | Filesystem isolation, snapshot ownership and image verification | IMPLEMENTED_UNVERIFIED | directory-relative access, signed manifests and tenant storage |
| G8 | Audit events for security-sensitive mutations | VERIFIED_IMPLEMENTED | Local mutating requests audit request and response. PostgreSQL integration confirms administrative records. |
| G9 | Live seccomp, cgroups and isolation enforcement | BLOCKED_INFRASTRUCTURE | requires production backend on a qualified node |

## H Control plane

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| H1 | Organization and user administration, memberships and keys | VERIFIED_IMPLEMENTED | Administrator signup, tenant bootstrap key, member role and revocation use real PostgreSQL |
| H2 | Node registry, enrollment, health and node credentials | VERIFIED_IMPLEMENTED | Node enrollment, wrong credential denial, heartbeats and lease auth verified in PostgreSQL |
| H3 | Allocation, quotas and transactional scheduling | VERIFIED_IMPLEMENTED | Two-node allocation, repeated create and rejected quota overflow exercised |
| H4 | Lease handling, machine state persistence and reconciliation | VERIFIED_IMPLEMENTED | Lease completion, stale lease rejection and fenced recovery reassignments verified with simulated node observations |
| H5 | Usage accounting, tariffs and billing outbox | VERIFIED_IMPLEMENTED | Metering replay produces no duplicate usage or outbox rows. Billing HMAC delivery exercised using test TLS. |
| H6 | Administrative audit coverage | VERIFIED_IMPLEMENTED | Attempt records omit request payloads and credential contents. Hosted SQL audit totals inspected. |
| H7 | Apply historical database migrations on PostgreSQL | VERIFIED_IMPLEMENTED | All nine PostgreSQL migrations apply, reapply and reject a changed digest |
| H8 | Repeatable non-KVM hosted database test suite | VERIFIED_IMPLEMENTED | Orchestrator starts and stops a temporary Unix-only PostgreSQL 16 instance |
| H9 | Database unavailable and authentication paths | IMPLEMENTED_UNVERIFIED | bounded psql processes and error mapping |

## I Public API

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| I1 | Local lifecycle and machine state endpoints | VERIFIED_IMPLEMENTED | Lifecycle and status exercised by the Python SDK and compiled CLI |
| I2 | Guest exec, status, cancellation, streaming and file endpoints | VERIFIED_IMPLEMENTED | Guest handlers, cancellation and streaming exercised through the API gateway contract |
| I3 | Checkpoint, backup and disk APIs | VERIFIED_IMPLEMENTED | Checkpoint and backup scratch integrity exercised. Live disk growth compiled and prepared separately. |
| I4 | Hosted lifecycle, image, organization, billing and admin APIs | VERIFIED_IMPLEMENTED | Hosted APIs exercised for tenant, node, lease, placement, usage, audit and fencing. Image and relay paths have separate component scope. |
| I5 | Methods, response codes and error schemas | VERIFIED_IMPLEMENTED | Machine route methods return structured errors and Allow. Tested HTTP 405 in both APIs. |
| I6 | Request identifiers and idempotency | VERIFIED_IMPLEMENTED | Request identifiers, scoped create replay and signed request binding exercised |
| I7 | Machine inventory pagination | VERIFIED_IMPLEMENTED | Local and hosted machine pages use a bounded limit and ascending cursor. Clients follow pages. |
| I8 | OpenAPI accuracy and admin coverage | IMPLEMENTED_UNVERIFIED | Versioned local, hosted admin and node protocol schemas include methods and field types. Links and references checked. |
| I9 | API contract suite | VERIFIED_IMPLEMENTED | Local and hosted test fixtures validate response codes, ownership, paging, idempotency and methods |

## J Python SDK

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| J1 | Installation, client initialization and authentication | VERIFIED_IMPLEMENTED | Built a wheel, installed into a temporary target, and imported the installed client |
| J2 | Machine creation, inspection, list and lifecycle | VERIFIED_IMPLEMENTED | Python client creates, inspects, paginates and runs the lifecycle through a real HTTP handler |
| J3 | Exec, streaming, cancellation and error handling | VERIFIED_IMPLEMENTED | SDK tests cover retry policy and stream errors. Workflow covers output, cancel and deadlines. |
| J4 | File and checkpoint methods | VERIFIED_IMPLEMENTED | SDK workflow uploads, lists, downloads, checkpoints, restores and removes files |
| J5 | Safe read retries and type annotations across public methods | VERIFIED_IMPLEMENTED | Typed resource and workflow methods. GET retry policy verified and mutations sent once. |
| J6 | SDK serialization, workflow and retry tests | VERIFIED_IMPLEMENTED | SDK unit and developer workflow gates run in make verify |
| J7 | SDK documentation | VERIFIED_IMPLEMENTED | API and verification guides document socket, hosted state, retry and list behaviors |

## K CLI

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| K1 | Doctor and artifact verification output and exit codes | VERIFIED_IMPLEMENTED | cmd/cli tests cover parsing and diagnostics |
| K2 | Machine, file, execution, checkpoint and backup commands | VERIFIED_IMPLEMENTED | Compiled CLI exercises machine creation and listing, removal and checkpoint deletion through the API |
| K3 | Arguments, endpoint config and bearer auth | VERIFIED_IMPLEMENTED | CLI passes environment credentials to the protected Unix test endpoint |
| K4 | Help, error, JSON and streamed output coverage | VERIFIED_IMPLEMENTED | Simulated API workflow exercises CLI streamed execution and binary upload/download as well as bounded JSON output. |
| K5 | CLI tests against a real API handler | VERIFIED_IMPLEMENTED | The CLI is built and invoked from the simulated developer workflow |

## L Self-hosted deployment

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| L1 | Local install, service accounts, split services and health | IMPLEMENTED_UNVERIFIED | Packages include host, gateway and optional control-plane units. Scratch activation passed. |
| L2 | Local scheduler and file metadata without cloud | VERIFIED_IMPLEMENTED | Basic runtime, scheduler and metadata operate in the software fixture without hosted credentials |
| L3 | PostgreSQL metadata option and setup | VERIFIED_IMPLEMENTED | File records imported and read through PostgreSQL metadata |
| L4 | Runtime guest image setup | VERIFIED_IMPLEMENTED | Base, Python and Node fixtures built ext4 images. The pinned Ubuntu test disk contains the exact dev.3 guest binary and enabled service. |
| L5 | Storage, networking and monitor configuration | IMPLEMENTED_UNVERIFIED | deployment and operations docs |
| L6 | Upgrade, rollback, backup, restore implementation | VERIFIED_IMPLEMENTED | Scratch signature activation and rollback plus checkpoint and encrypted backup restore tests passed |
| L7 | Installed node and image qualified on physical hardware | BLOCKED_INFRASTRUCTURE | requires operator, trusted image, KVM and network delegation |

## M Hosted deployment

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| M1 | Multi-tenant and multi-node placement | VERIFIED_IMPLEMENTED | PostgreSQL exercises tenant isolation and placement on two enrolled node records |
| M2 | Quotas, resource accounting, usage and billing boundaries | VERIFIED_IMPLEMENTED | Usage deltas, reservations and signed outbox receiver behavior exercised without provider access |
| M3 | Signed image distribution and managed backup storage | IMPLEMENTED_UNVERIFIED | publisher, cache and encrypted shared replica |
| M4 | Administrative APIs, dashboard and monitoring | IMPLEMENTED_UNVERIFIED | control-plane admin routes and counters |
| M5 | Node failure reconciliation and external fencing | VERIFIED_IMPLEMENTED | PostgreSQL recovery tests plus real EC2 source stop observation and same-machine-ID restore on the destination node. |
| M6 | Multiple real nodes and hosted recovery | VERIFIED_IMPLEMENTED | Two-node KVM placement, direct private TLS, encrypted off-host restore, idempotent recovery, tenant isolation and reservation release passed. |

## N Observability

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| N1 | Structured logs, request identifiers and execution history | VERIFIED_IMPLEMENTED | Request identifiers and bounded guest execution output observed in the developer workflow |
| N2 | Host health, fleet, HTTP errors and Prometheus | VERIFIED_IMPLEMENTED | Prometheus request, errors, fleet and resource counters tested |
| N3 | OTLP traces and configured audit logs | IMPLEMENTED_UNVERIFIED | OTLP request and partial-success responses are unit tested. Delivery to an independent collector remains unqualified. |
| N4 | Sensitive diagnostics and control-plane observability validation | IMPLEMENTED_UNVERIFIED | Gateway drops unrelated request headers and OTLP uses route labels. Independent collector, rate and redaction review remain open. |

## O Release engineering

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| O1 | Versioned reproducible archive, checksums and SPDX | VERIFIED_IMPLEMENTED | Signed scratch build and independent clean-checkout reproductions matched unsigned payload checksums |
| O2 | Debian build and package metadata | VERIFIED_IMPLEMENTED | Debian package compiled, checked and generated for dev.3 |
| O3 | RPM package recipe | VERIFIED_IMPLEMENTED | RPM built with rpmbuild 4.18.2 and inspected for metadata and contents |
| O4 | Manifest signing and signed activation | VERIFIED_IMPLEMENTED | Temporary key signed two builds. Activation rejected a changed manifest and rolled back safely. |
| O5 | Dependency pinning, license inventory and changelog | VERIFIED_IMPLEMENTED | Two independent builds reproduced the pinned test guest. Verified vendor signatures, 267 Ubuntu package copyright records, matching signed kernel source and included notices. |
| O6 | Dependency and security scanning | VERIFIED_IMPLEMENTED | Go vulnerability and npm audit gates executed with no findings |
| O7 | Unified verification gates and structured report | VERIFIED_IMPLEMENTED | All 16 software checks passed together. Four host checks report BLOCKED_INFRASTRUCTURE. |
| O8 | CI workflow | IMPLEMENTED_UNVERIFIED | Versioned CI workflow runs make verify and retains logs. Remote CI execution is unverified. |
| O9 | Documentation validation and release install coverage | VERIFIED_IMPLEMENTED | Documentation checks, SDK install, package inspection and scratch signed activation passed |
| O10 | Infrastructure qualification entry point | VERIFIED_IMPLEMENTED | Opt-in workload, network fixtures, cgroup and pidfd recovery probes with explicit blocked classification |
