# Final known limitations

## Software and verification

- The partial release requirement is independent license and provenance
  verification for the selected guest distribution and reproducibility of those
  image bytes. The builder packages an operator-prepared userland and records
  its digest. Reviewed and pinned kernel and image inputs are needed for a
  redistributable guest image. The runtime packages include Go notices.
  [Image preparation](../../images/base/README.md)
- Additional software coverage remains for node-side signed image cache
  population, very high concurrency and interrupted storage recovery, the
  complete remote CLI streaming workflow, and delivery to an independent OTLP
  collector. The corresponding source paths are accounted for by the
  implemented-unverified entries. [Feature matrix](FINAL_FEATURE_COMPLETENESS_MATRIX.md)
- Memory and device-state snapshots are reserved for separate qualification.
  Current checkpoints capture the stopped root filesystem. Legacy VMMs without
  process receipts need an operator to identify and clean them up before
  adoption. [Machine lifecycle](../architecture/MACHINE_LIFECYCLE.md)
- The Go module path and release branding are temporary. The local archive
  uses checksums. Publishing and trusted production signing are release-owner
  responsibilities. [Brand candidates](../BRAND_CANDIDATES.md)

## Infrastructure and security

- Guest boot, virtio-vsock transport, Jailer and seccomp enforcement, real
  cgroups, TAP and nftables isolation, physical storage behavior, and
  multi-node operation are `BLOCKED_INFRASTRUCTURE` on this server.
- Source-address and metadata filtering require qualified guest-to-network
  observations. Host, guest, and image dependencies require independent
  security review. The Go and npm scans cover their respective dependency
  sets. [Threat model](../security/THREAT_MODEL.md)
- Hosted recovery is cold. The operator must fence the source node and supply
  an authenticated replica plus the correct backup keys. Work after the most
  recent completed replica may be lost. [Hosted recovery](../deployment/CONTROL_PLANE.md)
