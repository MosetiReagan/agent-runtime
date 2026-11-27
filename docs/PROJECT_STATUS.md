# Project status

Milestone 0: **INCOMPLETE; infrastructure acceptance BLOCKED**. No milestone is
complete. No runtime release exists. Host classification: **UNSUPPORTED**.

Implemented: Go doctor CLI, actual host audit, opt-in Firecracker/vsock proof tool,
trusted guest echo diagnostic, scratch storage feasibility, local tests and design
documents. Actual tests/results are in TEST_EVIDENCE.md; raw evidence is retained.
No host service, firewall, routes, kernel modules or device permissions were changed.

Incomplete: actual jailed guest boot/transport, trusted reproducible images, guest
network/storage feasibility. No M1 runtime/backend/agents or later milestone code
is claimed. No security or performance acceptance has passed through mocks.

Next: fix any recorded local test failures; obtain a KVM-capable individually
qualified host; verify/pin supported matching Firecracker/Jailer and trusted images;
run actual jailed boot/vsock proof, approved guest network tests and guest disk
persistence checks. Only then close M0 and proceed to M1.

## Latest code increment — tests deferred

Implemented experimental local artifact manifest validation/content hashing,
`artifacts verify`, private evidence collection and mount-free diagnostic ext4
rootfs population from a trusted userland. Authored artifact/parser/CLI tests.
The user requested coding now and test execution later. No build, vet, test suite
or infrastructure probe was run for this new code. Only formatting/static source
review and Git whitespace checks were performed. Previous passing results apply
to the earlier revision only. Runtime remains M0; no M1 gate is bypassed.

The earlier unsupported upstream version/support claim has been withdrawn. No
Firecracker release has been independently selected/pinned or qualified yet.

## Runtime source implementation increment

The user authorized implementation to continue despite blocked infrastructure.
Added a first runtime vertical slice: typed machine API, atomic single-node file
metadata with process lock, lifecycle/admission/idempotency, jailed Firecracker
launcher, authenticated guest HTTP over vsock, bounded guest command execution
and files, stopped-filesystem checkpoint copies, API authorization/rate limiting,
Python SDK, guest/host daemon entrypoints, systemd examples and build script.
This is source implementation, not completed product or verified acceptance.

Outstanding source gaps: PostgreSQL metadata/control plane, hosted organizations
/users/registration/scheduling/billing/admin, safe orphan adoption and cgroup
cleanup, per-machine VMM identities, graceful guest shutdown, actual disk resize/
quota allocation, encrypted/atomic checkpoint metadata and backup/retention, TAP/
netns/nftables policies, streaming output, complete CLI/OpenAPI/TypeScript SDK,
packages/install/upgrade/rollback, instrumentation, signed releases/SBOM/scanning,
recovery/stress/security tests and benchmark runner. No network device is attached
by this backend, so the current source provides no authorized network access.

Important limitations: one configured VMM UID/GID is shared; do not run untrusted
multi-tenant workloads. API and privileged launch currently share a local process;
only a 0600 Unix socket is exposed. Existing metadata is fail-closed after host
process restart; live VMM adoption and cleanup remain incomplete. File paths are
checked for symlinks but are not race-resistant against concurrent malicious guest
mutation. Credentials are per boot, without automatic expiry/rotation during boot.
Checkpoint operations are not serialized with lifecycle actions and need locking.

Build checks may be run to find compilation errors; test suite and real hardware
validation remain deferred. This increment supersedes earlier NOT_IMPLEMENTED
labels only for source modules listed here, not their acceptance or security.
