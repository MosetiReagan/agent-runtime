# Changelog

## 0.1.0 — community release

- Publish Linux amd64 runtime archives, Debian/RPM packages and Python/TypeScript
  client packages with signed checksums and redistribution notices.
- Adopt a practical community-release checklist. Independent operator acceptance,
  hosted-service SLOs and broader profile qualification remain deployment
  assurance work, rather than universal publication blockers.
- Retain the dev.7 lifecycle, isolation/resource, recovery and measured local
  concurrency/backlog fixes and evidence. Publish final release verification
  separately with exact artifact hashes and explicit limitations.
- Update installation, supported-version and security-reporting guidance; retain
  legacy CLI/import/environment names and existing configuration/data paths.

## 0.1.0-dev.7

- Finish installation/bootstrap, protected credential ownership, package service
  hooks, SPDX dependency-license provenance and TypeScript publication checks.
- Fix the organization read route's untyped SQL parameter, apply configured SQL
  statement timeouts, validate migration version rows and report invalid config
  fields including overlong jailed Unix socket paths before provisioning.
- Add opt-in real PostgreSQL/HTTP mixed-route and dispatch/billing backlog
  measurements, held-relay isolation, bounded 10,000-node refresh measurements,
  request-metrics benchmarks and larger guest-tier measurement support.
- Delete benchmark checkpoints while guests are stopped; retain fresh exact-artifact
  local qualification and passing concurrency/backlog/guest-tier reference results.
- Preserve exact-artifact qualification and independent release acceptance as
  separate gates; no production approval is implied by a development version.

## 0.1.0-dev.6 — software hardening candidate

- Record the supplied second independent review of `afacbe6`, its security and
  licensing conclusions, open remediation and operational acceptance gates.
  Retain fresh exact-artifact dev.6 local-profile qualification separately from
  historical dev.5 hardware evidence.
- Separate software, boot/transport and artifact-bound profile verdicts; reject
  incomplete, stale, malformed and mismatched release evidence.
- Bound tenant/node/admin admission and replace per-query psql processes with
  separate parameterized pgx pools; propagate cancellation and typed errors.
- Add forward migration 010 for confirmed disk size and conservative resize
  reconciliation, with crash-phase and real-PostgreSQL regression coverage.
- Add private database backup/restore tooling, an isolated data-equality restore
  drill, credential rotation endpoint/runbooks and private vulnerability reporting.
- Add shared Python/TypeScript/CLI contracts, TypeScript integration and bounded
  responses, parser fuzzing, workflow SHA pins, immutable Compose inputs and
  signed-by-default archives. Add weekly Dependabot updates for Go, npm, Docker,
  and GitHub Actions. Add explicitly unqualified hardening profiles and benchmark
  tooling.
- Unify source versions. Historical hardware results remain attached to their
  original binaries; dev.6 has no inherited KVM qualification.

## 0.1.0-dev.5 / dev.5.2 — historical qualified artifacts

- Correct restart supervision, process/cgroup draining, Jailer PID-file cleanup
  and owned conntrack cleanup after failures discovered in real host runs.
- Retain passing single-node, routed, two-node and externally fenced recovery
  evidence from November 29, 2026. Exact runtime/guest hashes and scope are in
  [release readiness](docs/RELEASE_READINESS.md); later rebuilds are separate.

## Runstead rename (included in the reconciled development history)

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
- Preserve the dev.3 KVM failure evidence. The subsequent dev.4 retest failed persistent restart; the dev.5 corrective
  run and its distinct artifacts passed. Keep both outcomes as historical evidence. [Dev.3 findings](docs/audits/KVM_QUALIFICATION_2026-11-29.md)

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
