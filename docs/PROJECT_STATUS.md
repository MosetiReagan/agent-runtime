# Project status

The runtime remains experimental. The current development host could not open
KVM for guest provisioning, so Milestone 0 acceptance remains **BLOCKED**.
Every later milestone still needs acceptance evidence.
[Host audit](architecture/INITIAL_ENVIRONMENT_AUDIT.md)

## Self-hosted runtime

- Firecracker startup uses a read-only bootstrap drive, authenticated vsock and
  per-machine UID/GID reservations. The supervisor records process identity
  before launch, checks cgroup placement, and clears devices, networking and
  empty cgroups after exit.
- The optional routed IPv4 profile configures a guest interface and restricts
  forwarding and egress through nftables. The default profile attaches no NIC.
- Guest disks use reflinks or sparse copying and have a bounded virtual size.
  Stopped guests can use integrity-checked checkpoints or encrypted backups
  with expiry and same-tenant restore.
- The local CLI and SDKs cover machine lifecycle and execution. Guest file APIs
  use workspace-relative descriptors. The Python and TypeScript clients have
  source for streaming execution.

## Hosted control plane

PostgreSQL stores tenant quotas, hashed API keys, node enrollments, placement and
lifecycle jobs. Enrolled nodes claim leases over HTTPS and report the outcome of
create, start, stop and delete. Hosted guest API routing, user and role management,
metering, billing, storage, image distribution and failover still require source
work. [Hosted deployment](deployment/CONTROL_PLANE.md)

## Distribution and acceptance

The repository includes Debian and RPM package builders, local versioned archives
with an SPDX SBOM, optional manifest signing and a signature-verifying binary
switch. Runtime test execution was deferred at the user's request. Keep release
acceptance open until the build inputs and behavior are qualified on the intended
infrastructure. [Evidence](TEST_EVIDENCE.md) and [remaining source work](MASTER_REQUIREMENTS_MATRIX.md)
