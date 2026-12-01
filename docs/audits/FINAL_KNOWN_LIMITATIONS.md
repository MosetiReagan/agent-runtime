# Final known limitations

## Software and verification

- The pinned qualification guest has verified vendor signatures, a package
  copyright inventory, and reproduced disk bytes. Production redistribution
  still requires a trusted production publisher signature and confirmation that
  the intended redistribution satisfies its corresponding-source obligations.
  The supplied [second independent licensing review](SECOND_INDEPENDENT_REVIEW_DEV6.md)
  reports no Critical/High findings and identifies first-party metadata and SBOM
  follow-ups. [Qualification guest](../deployment/QUALIFICATION_GUEST.md)
- Further acceptance still covers high concurrency and interrupted storage
  recovery, delivery to an independent OTLP collector, production publisher
  deployment, and production external billing delivery. The simulated CLI
  workflow covers streaming execution and binary file transfer.
  [Feature matrix](FINAL_FEATURE_COMPLETENESS_MATRIX.md)
- Memory and device-state snapshots are reserved for separate qualification.
  Current checkpoints capture the stopped root filesystem. Legacy VMMs without
  process receipts need an operator to identify and clean them up before
  adoption. [Machine lifecycle](../architecture/MACHINE_LIFECYCLE.md)
- Runstead is the current project name and Go module path. Production publishing
  and trusted signing remain release-owner responsibilities. Historical branding
  candidates are retained in [the naming record](../BRAND_CANDIDATES.md).

## Infrastructure and security

- Guest boot, virtio-vsock, Jailer/seccomp, cgroups, TAP/nftables isolation,
  filesystem growth, routed enforcement, and two-node cold recovery passed on
  the qualified hosts. The hosts were in one availability zone; cross-zone
  failure and production availability are not qualified.
- Source-address and metadata filtering passed with controlled guest/network
  observations. The Go and npm dependency scans passed. The supplied
  [second independent review](SECOND_INDEPENDENT_REVIEW_DEV6.md) reports no new
  exploitable security finding; its availability, installation and operational
  follow-ups remain open. [Threat model](../security/THREAT_MODEL.md)
- Hosted recovery is cold and operator-fenced. It restores from the latest
  completed authenticated replica, so work after that backup may be lost.
  [Hosted recovery](../deployment/CONTROL_PLANE.md) ·
  [Real-host recovery evidence](FENCED_RECOVERY_2026-11-29.md)
