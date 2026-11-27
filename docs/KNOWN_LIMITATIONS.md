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
- No trusted boot image builder/distributor exists. Hash checking is not signature
  authentication; the echo protocol is not the production guest agent protocol.
- A reflink/integrity scratch success is not runtime checkpoint/persistence,
  encryption, authorization, crash consistency, quotas, backups or memory snapshots.
- No dependency/vulnerability/license audit, SBOM, artifact signing, independent
  install, recovery/load/security test or performance benchmark has been completed.
- Namespace/module/brand and maintainer security contact are placeholders/unset.
