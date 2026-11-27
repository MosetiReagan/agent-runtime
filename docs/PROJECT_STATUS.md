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
