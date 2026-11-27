# Known limitations

- M0 actual guest boot/transport/network/storage gates remain BLOCKED. There is
  no executable machine runtime, daemon, command agent, API, SDK or scheduler.
- Doctor does not establish cgroup enforcement/delegation, aggregate nested
  ancestor ceilings, quota enforcement, supported artifact provenance or actual
  guest isolation. Its preflight classification is never production qualification.
- Firecracker/Jailer and images are not pinned to verified local artifacts yet.
  Upstream release-policy review alone is not a provenance/advisory audit.
- The proof requires a separately operator-launched jailed VMM. Confirmation is
  not proof of Jailer enforcement. It configures and starts the dedicated guest
  but neither owns nor stops the process; explicit operator cleanup is required.
- The proof's staged paths must correspond exactly to /kernel and /rootfs.ext4
  in that jail. It is a trusted-local-operator tool, not a remote privileged API.
- A new untested rootfs population helper requires an already trusted userland;
  no qualified reproducible image build/distribution pipeline exists. Hash checking
  is not signature authentication; the echo is not a production guest protocol.
- A reflink/integrity scratch success is not runtime checkpoint/persistence,
  encryption, authorization, crash consistency, quotas, backups or memory snapshots.
- No dependency/vulnerability/license audit, SBOM, artifact signing, independent
  install, recovery/load/security test or performance benchmark has been completed.
- Namespace/module/brand and maintainer security contact are placeholders/unset.

- Latest increment: artifact verifier, evidence collector and rootfs helper are
  unbuilt/untested at user request. Existing test evidence predates these changes.
  Artifact verification is a trusted local operator tool, not race-resistant
  privileged staging. Binary version metadata is declared, not independently read.
- Collector capture is capped, but temporary subprocess output spool disk usage
  is not hard-bounded. Use trusted local commands only; resource hardening is pending.

## New runtime source: not ready for deployment

Source exists for a runtime vertical slice; see PROJECT_STATUS.md for exact gaps.
Incomplete durable VMM identity reservations, incomplete orphan/cgroup cleanup, checkpoint atomicity
and locking, guest path race resistance and absent network implementation prevent
secure multi-tenant deployment. Full master directive is NOT complete.

## Interface/network planning increment

Runtime CLI/streaming and SDK changes have compilation/source review only, no test
qualification. Network scaffolding cannot yet provide guest egress and is not wired
into startup. VMM UID/GID mapping now varies per machine but persistent collision
reservations and orphan ownership remain incomplete. An installed namespace policy
is not evidence of isolation. SDK transport and protocol code require real end-to-end
validation. TypeScript dependency version is an unverified build-time selection and
requires dependency/advisory audit before release.

## Network/control-plane/tooling increment

Routed plan application needs runtime integration, rollback, tested idempotent
cleanup and explicit host-address policy; do not run it on production. PostgreSQL
queries/schema are unexecuted and require transaction/concurrency/retry tests. The
control-plane is a partial foundation, not a managed service. The psql adapter
currently captures trusted DB output without a hard byte cap. Release/install
scripts are experimental; no signatures, SBOM, vulnerability audit, packages or
transactional upgrade/rollback exist. Compose tag is an unverified example.
