# Known limitations

Current software, supply-chain, and infrastructure results are summarized in
the [final known limitations](audits/FINAL_KNOWN_LIMITATIONS.md) and
[release readiness](RELEASE_READINESS.md).

- Dedicated dev.5.2 KVM qualification passed for single-node, routed, two-node
  hosted placement, direct private TLS, off-host encrypted restore, and
  same-machine recovery after externally verified EC2 fencing. The two
  qualification hosts shared one availability zone. Cross-zone disaster
  recovery and production availability are not established.
  [Fenced recovery](audits/FENCED_RECOVERY_2026-11-29.md)
- Hosted recovery is cold and operator-fenced. It restores the most recent
  completed backup, so data written afterward can be lost. Reintroduce a
  stopped source only after decommissioning its old ownership state and
  protecting it from automatic service rejoin. [Control plane](deployment/CONTROL_PLANE.md)
- The supported loadout uses IPv4. Port publication requires an operator
  address, range, and source prefixes. Shared IPAM directories must remain
  stable while active connections hold leases.
  [Networking](architecture/NETWORK_IMPLEMENTATION.md)
- Memory and device-state snapshots remain separate from stopped-disk
  checkpoints. Legacy VMMs without process receipts need operator
  reconciliation before adoption. [Lifecycle](architecture/MACHINE_LIFECYCLE.md)
- The supplied [second independent review](audits/SECOND_INDEPENDENT_REVIEW_DEV6.md)
  reports no Critical/High security/licensing findings. Installation startup,
  stream admission fairness, capacity/performance acceptance, signing procedures
  and licensing metadata remain open findings. Trusted production signing keys
  and independent install/upgrade acceptance remain release-owner tasks.
  [Release readiness](RELEASE_READINESS.md)
