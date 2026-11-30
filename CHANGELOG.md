# Changelog

## Unreleased

- Rename the project to Runstead, with a `runstead` CLI, `runstead` Python
  distribution, `@runstead/client` TypeScript package, Runstead release archives
  and OS packages, and the Go module `github.com/MosetiReagan/runstead`.
- Preserve the former CLI and Python import names, legacy environment-variable
  fallbacks, existing service/data paths, and signed-data formats. Historical
  qualification evidence retains its original names and checksums.
  [Naming and migration details](docs/RENAMING.md)

## 0.1.0-dev.4

- Grow mounted ext4 through the kernel filesystem ioctl at startup and during
  live disk resize. The block device is opened read-only to measure capacity.
- Return the allocated machine ID after local provisioning failure. The
  qualification harness destroys the identified failed guest and checks that
  live disk expansion increases the filesystem size.
- Preserve the dev.3 KVM failure evidence. The corrected guest awaits a fresh
  qualification run. [Dev.3 findings](docs/audits/KVM_QUALIFICATION_2026-11-29.md)

## 0.1.0-dev.3

- Preserve failed create results across replay and reconcile interrupted cleanup.
- Add disposable root disks, stopped-checkpoint deletion, and paginated inventories.
- Validate gateway credential scopes, audit hosted mutations, and document hosted
  administrative and node protocols.
- Verify the Python SDK and CLI through a test-only backend with real
  guest handlers. Exercise PostgreSQL placement, leases, metering, and fenced
  reassignment with a private database.
- Package the hosted service and guest image profiles. Build Debian, RPM, and
  reproducible archive artifacts with Go redistribution notices.
- Add `make verify` and the qualified-host probes. [Audit results](docs/audits/FINAL_IMPLEMENTATION_AUDIT.md)

## Earlier development increments

- Initial Go host qualification CLI and raw actual host evidence.
- Opt-in jailed VMM API/vsock diagnostic; real guest validation blocked.
- Scratch reflink/integrity feasibility and unit/regression tests.
- M0 architecture, threat model and explicit failed release decision.
- No runtime release or completed milestone.

### Latest increment — execution deferred

- Strict local artifact manifests and content verification CLI.
- Private evidence collector and diagnostic rootfs population helper.
- Added unexecuted validation/parser/CLI tests.
- Withdrawn unsupported upstream release-version claim.

### Continued implementation

- Runtime CLI, incremental execution output and node discovery.
- TypeScript SDK and Python Unix-domain API transport.
- Checkpoint lifecycle locking and per-machine derived VMM identities.
- OpenAPI source and explicit incomplete network scaffold/policy code.

### Network/control-plane/tooling source

- Routed namespace/NAT plans and durable slot reservations (not runtime-integrated).
- PostgreSQL schema/repository and serializable capacity reservation.
- Partial restricted control-plane daemon and authenticated Prometheus counters.
- Explicit install/development archive scripts and supporting DB Compose example.
- Actual API-latency collector; no benchmark results.
