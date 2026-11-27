# Known limitations

The current software verification, supply-chain and infrastructure status
is tracked in the [final known limitations](audits/FINAL_KNOWN_LIMITATIONS.md).

- The recorded host audit could not open KVM for guest provisioning. Real guest
  boot, network enforcement, backup recovery, and multi-node qualification
  remain open. [Host audit](architecture/INITIAL_ENVIRONMENT_AUDIT.md)
- Live adoption requires a durable process receipt. Drain older unjournaled
  jails before switching supervisors. A boot with rotating tokens needs the
  current guest agent and synchronized guest UTC. [Lifecycle](architecture/MACHINE_LIFECYCLE.md)
- The supported loadout uses IPv4. Port publication requires a dedicated
  operator address, range and source prefixes. Shared IPAM directories must
  remain stable while active connections hold leases. [Networking](architecture/NETWORK_IMPLEMENTATION.md)
- Hosted recovery is cold and operator-fenced. It restores from the selected
  backup, so it can lose work created after the last completed replica.
  Reintroduce a fenced node with a new identity after decommissioning its stale
  guests. [Control plane](deployment/CONTROL_PLANE.md)
- Memory/device-state snapshots remain an advanced feature. This release uses
  stopped disk checkpoints and encrypted backup files. [Storage design](architecture/STORAGE_DESIGN.md)
- Build, package installation and dependency qualification are separate gates.
  The Firecracker lock records the upstream review date. Publisher trust and
  package activation depend on keys approved for the deployment.
  [Release readiness](RELEASE_READINESS.md)
