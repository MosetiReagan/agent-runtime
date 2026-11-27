# Initial feature completeness matrix

Baseline commit `add16b3`. Each row is one capability for the release score. `VERIFIED_IMPLEMENTED` and `IMPLEMENTED_UNVERIFIED` count as software implemented. `BLOCKED_INFRASTRUCTURE` rows record separate hardware acceptance and are excluded from the software denominator. The status describes the evidence for the specific row.

## A Core runtime

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| A1 | Initialization and local capacity | IMPLEMENTED_UNVERIFIED | internal/node/run.go → Engine and repository |
| A2 | Create, configure, and replay a machine | PARTIALLY_IMPLEMENTED | Engine.create can return success on replay of a failed create |
| A3 | Start, stop, restart and delete journal | VERIFIED_IMPLEMENTED | internal/runtime/operations_test.go covers restart replay and interruptions |
| A4 | Transitions and metered runtime | IMPLEMENTED_UNVERIFIED | internal/lifecycle/state.go and Engine.transition |
| A5 | Concurrent operations and allocation | IMPLEMENTED_UNVERIFIED | keyed machine locks and serialized admission |
| A6 | Failure recovery, reconcile and clean up | PARTIALLY_IMPLEMENTED | cleanup failures can leave a failed machine outside periodic reconciliation |
| A7 | Live disk allocation accounting | IMPLEMENTED_UNVERIFIED | Engine.ResizeDisk reserves before applying |
| A8 | Development/test SDK workflow | NOT_IMPLEMENTED | no simulated-backend end-to-end suite |

## B Virtualization backend

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| B1 | Backend abstraction and Firecracker dispatch | IMPLEMENTED_UNVERIFIED | internal/virtualization/backend.go and internal/node/run.go |
| B2 | Firecracker configuration generation and validation | PARTIALLY_IMPLEMENTED | Jailer arguments and VMM HTTP requests are embedded in Start |
| B3 | Verified kernel, disk and bootstrap attachment | IMPLEMENTED_UNVERIFIED | firecracker.Start stages files and issues drive configuration |
| B4 | Process monitoring and authenticated recovery | IMPLEMENTED_UNVERIFIED | Linux boot identity, start time, pidfd and receipts |
| B5 | Shutdown, termination and VMM failure path | IMPLEMENTED_UNVERIFIED | guest poweroff then pidfd termination and cleanup |
| B6 | Controlled process and fake VMM API unit tests | NOT_IMPLEMENTED | no tests under internal/virtualization |
| B7 | Real KVM, Jailer and Firecracker boot | BLOCKED_INFRASTRUCTURE | requires a qualified Linux host |

## C Host agent

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| C1 | Node enrollment, unique credentials, heartbeat and reports | IMPLEMENTED_UNVERIFIED | hosted worker posts to the backed internal API |
| C2 | Local communication and privileged separation | IMPLEMENTED_UNVERIFIED | systemd gateway → peer-checked private Unix socket |
| C3 | Supervision, attachment and consumption accounting | IMPLEMENTED_UNVERIFIED | node wiring to engine, backend, fleet metrics and worker |
| C4 | Restart recovery and orphan disposition | PARTIALLY_IMPLEMENTED | durable receipts can be adopted; failed cleanup and legacy state need attention |
| C5 | Config validation and credential separation | PARTIALLY_IMPLEMENTED | key hash duplicates can make tenant mapping ambiguous |
| C6 | Host agent and gateway component verification | NOT_IMPLEMENTED | entry-point wiring has no component tests |

## D Guest agent

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| D1 | Initialization and identity selection | IMPLEMENTED_UNVERIFIED | cmd/guest-agent reads bootstrap, configures disk/network and opens vsock |
| D2 | Rotating credentials and protocol window | VERIFIED_IMPLEMENTED | pkg/protocol/credentials_test.go exercises rotation |
| D3 | Health and version enforcement | IMPLEMENTED_UNVERIFIED | Guest.ServeHTTP authenticates and checks protocol before routing |
| D4 | Command execution and bounded output/streaming | IMPLEMENTED_UNVERIFIED | exec worker, capped buffers, NDJSON events |
| D5 | Cancellation, timeouts and process groups | IMPLEMENTED_UNVERIFIED | Guest execution context and cancel endpoint |
| D6 | Upload, download, listing and deletion | IMPLEMENTED_UNVERIFIED | descriptor-relative filesystem functions in files_linux.go |
| D7 | Graceful shutdown | IMPLEMENTED_UNVERIFIED | authorized guest poweroff route |
| D8 | Test actual guest HTTP handlers without KVM | NOT_IMPLEMENTED | no execution package tests |
| D9 | Guest startup and commands over real virtio-vsock | BLOCKED_INFRASTRUCTURE | requires real guest boot |

## E Storage engine

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| E1 | Base image staging, disk creation and attachment | IMPLEMENTED_UNVERIFIED | signed inputs, raw ext4, reflink or sparse copy |
| E2 | Persistent and nonpersistent storage semantics | PARTIALLY_IMPLEMENTED | persistence is stored as metadata; stop/start always retains root disk |
| E3 | Disk quotas, reservations and grow | IMPLEMENTED_UNVERIFIED | node and hosted disk admission with guest resize |
| E4 | Stopped filesystem checkpoints, metadata, integrity and restore | IMPLEMENTED_UNVERIFIED | internal/storage/checkpoints.go |
| E5 | Encrypted backups, expiry, replica and restore | IMPLEMENTED_UNVERIFIED | internal/storage/backups.go and replica.go |
| E6 | Tenant-controlled checkpoint deletion | NOT_IMPLEMENTED | checkpoint routes support create, list and restore |
| E7 | Tenant-scoped storage and machine disk deletion | IMPLEMENTED_UNVERIFIED | tenant/machine paths, WithStopped and Backend.Destroy |
| E8 | Storage behavior and corruption regression tests | NOT_IMPLEMENTED | no storage package tests |
| E9 | Live block and filesystem growth, real persistence and capacity | BLOCKED_INFRASTRUCTURE | requires a real guest and qualified filesystem |

## F Networking engine

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| F1 | TAP, namespaces, veth, NAT integration | IMPLEMENTED_UNVERIFIED | Manager.Prepare records a plan and applies networking steps |
| F2 | Default deny, CIDRs, metadata and management exclusions | IMPLEMENTED_UNVERIFIED | namespace and host nftables generators |
| F3 | Resolver policy and bandwidth bounds | IMPLEMENTED_UNVERIFIED | Build, guest bootstrap and VMM rate configuration |
| F4 | Port publication generator and validation | VERIFIED_IMPLEMENTED | internal/networking/publish_test.go tests emitted rules |
| F5 | Plan persistence, lease ownership and cleanup | IMPLEMENTED_UNVERIFIED | Manager tracks slots and removes owned objects |
| F6 | Configuration and privileged operations separation | PARTIALLY_IMPLEMENTED | pure policy builders exist; command rollback lacks a test seam |
| F7 | Actual network isolation and policy enforcement | BLOCKED_INFRASTRUCTURE | requires namespaces, kernel network privileges and a real guest |

## G Security

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| G1 | Local tenant authentication and resource ownership | IMPLEMENTED_UNVERIFIED | bearer digest mapped to tenant, store lookup with tenant |
| G2 | Hosted user, organization, role and expiring key checks | IMPLEMENTED_UNVERIFIED | control-plane principal query joins membership |
| G3 | Signed relay scopes and replay checks | VERIFIED_IMPLEMENTED | internal/relay/relay_test.go verifies signed request binding |
| G4 | Credential injection, config validation and sensitive data handling | PARTIALLY_IMPLEMENTED | boot secret and protected keys exist; duplicate digest binding and log review remain |
| G5 | Narrow privilege boundary and scoped requests | IMPLEMENTED_UNVERIFIED | gateway filtering and supervisor authenticated routes |
| G6 | Jailer configuration and normal seccomp path | IMPLEMENTED_UNVERIFIED | fixed arguments, identity separation, resource controls |
| G7 | Filesystem isolation, snapshot ownership and image verification | IMPLEMENTED_UNVERIFIED | directory-relative access, signed manifests and tenant storage |
| G8 | Audit events for security-sensitive mutations | PARTIALLY_IMPLEMENTED | local durable append and hosted lifecycle SQL events; hosted administration writes are not consistently audited |
| G9 | Live seccomp, cgroups and isolation enforcement | BLOCKED_INFRASTRUCTURE | requires production backend on a qualified node |

## H Control plane

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| H1 | Organization and user administration, memberships and keys | IMPLEMENTED_UNVERIFIED | accounts.go and admin routes |
| H2 | Node registry, enrollment, health and node credentials | IMPLEMENTED_UNVERIFIED | Postgres enrollment, heartbeat and claim routes |
| H3 | Allocation, quotas and transactional scheduling | IMPLEMENTED_UNVERIFIED | hosted_reserve and resize functions |
| H4 | Lease handling, machine state persistence and reconciliation | IMPLEMENTED_UNVERIFIED | Claim, Complete, reports and fenced cold recovery |
| H5 | Usage accounting, tariffs and billing outbox | IMPLEMENTED_UNVERIFIED | observation SQL and billing worker |
| H6 | Administrative audit coverage | PARTIALLY_IMPLEMENTED | hosted API mutations have uneven event records |
| H7 | Apply historical database migrations on PostgreSQL | VERIFIED_IMPLEMENTED | applied 001–008 to a fresh PostgreSQL 16.15 database |
| H8 | Repeatable non-KVM hosted database test suite | NOT_IMPLEMENTED | existing Make test used no database |
| H9 | Database unavailable and authentication paths | IMPLEMENTED_UNVERIFIED | bounded psql processes and error mapping |

## I Public API

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| I1 | Local lifecycle and machine state endpoints | IMPLEMENTED_UNVERIFIED | server.Server to Engine and Repository |
| I2 | Guest exec, status, cancellation, streaming and file endpoints | IMPLEMENTED_UNVERIFIED | server.Server tenant lookup → Guest client |
| I3 | Checkpoint, backup and disk APIs | IMPLEMENTED_UNVERIFIED | stopped storage callbacks and disk reservation |
| I4 | Hosted lifecycle, image, organization, billing and admin APIs | IMPLEMENTED_UNVERIFIED | controlplane.Server and migrations |
| I5 | Methods, response codes and error schemas | PARTIALLY_IMPLEMENTED | some local failures are plain text; wrong methods and validation conflict codes vary |
| I6 | Request identifiers and idempotency | IMPLEMENTED_UNVERIFIED | request ID and stateful keys; failure ambiguity tracked in A |
| I7 | Machine inventory pagination | NOT_IMPLEMENTED | both List handlers return unbounded arrays |
| I8 | OpenAPI accuracy and admin coverage | PARTIALLY_IMPLEMENTED | contract covers most public routes; several admin routes and errors absent |
| I9 | API contract suite | NOT_IMPLEMENTED | no API package tests |

## J Python SDK

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| J1 | Installation, client initialization and authentication | IMPLEMENTED_UNVERIFIED | pyproject and Unix/HTTP response transports |
| J2 | Machine creation, inspection, list and lifecycle | IMPLEMENTED_UNVERIFIED | Machines and Machine methods use REST |
| J3 | Exec, streaming, cancellation and error handling | IMPLEMENTED_UNVERIFIED | bounded reads, NDJSON terminal event, RuntimeErrorResponse |
| J4 | File and checkpoint methods | IMPLEMENTED_UNVERIFIED | serialized upload, raw download and lifecycle APIs |
| J5 | Safe read retries and type annotations across public methods | NOT_IMPLEMENTED | mostly untyped methods and no transport retries |
| J6 | SDK serialization, workflow and retry tests | NOT_IMPLEMENTED | tests discover only qualification checks |
| J7 | SDK documentation | PARTIALLY_IMPLEMENTED | example exists; retry and hosted/local conditions are sparse |

## K CLI

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| K1 | Doctor and artifact verification output and exit codes | VERIFIED_IMPLEMENTED | cmd/cli tests cover parsing and diagnostics |
| K2 | Machine, file, execution, checkpoint and backup commands | IMPLEMENTED_UNVERIFIED | cmd/cli/remote.go hits corresponding API routes |
| K3 | Arguments, endpoint config and bearer auth | IMPLEMENTED_UNVERIFIED | remoteClient and createArguments |
| K4 | Help, error, JSON and streamed output coverage | PARTIALLY_IMPLEMENTED | command entry points exist; remote command behavior lacks round-trip tests |
| K5 | CLI tests against a real API handler | NOT_IMPLEMENTED | baseline has no remote integration test |

## L Self-hosted deployment

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| L1 | Local install, service accounts, split services and health | IMPLEMENTED_UNVERIFIED | package scripts, systemd units, host/api config |
| L2 | Local scheduler and file metadata without cloud | IMPLEMENTED_UNVERIFIED | Engine admission; node.OpenRepository selects local store |
| L3 | PostgreSQL metadata option and setup | IMPLEMENTED_UNVERIFIED | namespace marker and migration 005 |
| L4 | Runtime guest image setup | PARTIALLY_IMPLEMENTED | only diagnostic rootfs population tool ships |
| L5 | Storage, networking and monitor configuration | IMPLEMENTED_UNVERIFIED | deployment and operations docs |
| L6 | Upgrade, rollback, backup, restore implementation | IMPLEMENTED_UNVERIFIED | signed upgrade script and tenant-scoped storage |
| L7 | Installed node and image qualified on physical hardware | BLOCKED_INFRASTRUCTURE | requires operator, trusted image, KVM and network delegation |

## M Hosted deployment

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| M1 | Multi-tenant and multi-node placement | IMPLEMENTED_UNVERIFIED | scheduler, node registry and organization scoping |
| M2 | Quotas, resource accounting, usage and billing boundaries | IMPLEMENTED_UNVERIFIED | database constraints and outbox receiver interface |
| M3 | Signed image distribution and managed backup storage | IMPLEMENTED_UNVERIFIED | publisher, cache and encrypted shared replica |
| M4 | Administrative APIs, dashboard and monitoring | IMPLEMENTED_UNVERIFIED | control-plane admin routes and counters |
| M5 | Node failure reconciliation and external fencing | IMPLEMENTED_UNVERIFIED | dispatch expiry, heartbeat and fenced recovery |
| M6 | Multiple real nodes and hosted recovery | BLOCKED_INFRASTRUCTURE | requires qualified compute and external fencing |

## N Observability

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| N1 | Structured logs, request identifiers and execution history | IMPLEMENTED_UNVERIFIED | slog, API header and bounded guest execution results |
| N2 | Host health, fleet, HTTP errors and Prometheus | IMPLEMENTED_UNVERIFIED | node metrics and control-plane readiness |
| N3 | OTLP traces and configured audit logs | IMPLEMENTED_UNVERIFIED | observability and audit packages |
| N4 | Sensitive diagnostics and control-plane observability validation | PARTIALLY_IMPLEMENTED | request fields bounded in some paths; no end-to-end tests |

## O Release engineering

| ID | Capability | Status | Execution path or gap |
|---|---|---|---|
| O1 | Versioned reproducible archive, checksums and SPDX | VERIFIED_IMPLEMENTED | dev.2 verification and source export normalization |
| O2 | Debian build and package metadata | VERIFIED_IMPLEMENTED | dev.2 checked independently |
| O3 | RPM package recipe | IMPLEMENTED_UNVERIFIED | no baseline rpmbuild results |
| O4 | Manifest signing and signed activation | IMPLEMENTED_UNVERIFIED | GPG detached signatures and upgrade script |
| O5 | Dependency pinning, license inventory and changelog | IMPLEMENTED_UNVERIFIED | Go standard library runtime, Firecracker lock, TS lock, Apache-2.0; upstream license review still needed |
| O6 | Dependency and security scanning | PARTIALLY_IMPLEMENTED | script exists; no automated gate or fresh CI |
| O7 | Unified verification gates and structured report | NOT_IMPLEMENTED | Make exposes build, test, vet, doctor and qualify |
| O8 | CI workflow | NOT_IMPLEMENTED | no checked-in CI pipeline |
| O9 | Documentation validation and release install coverage | PARTIALLY_IMPLEMENTED | no link check or sandboxed package/activation test |
| O10 | Infrastructure qualification entry point | PARTIALLY_IMPLEMENTED | manual proof and local workload harness exist; status reporting and complete cases absent |
