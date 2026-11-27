# Known limitations

- The current development environment could not open KVM for provisioning.
  Real guest boot, vsock, egress isolation, recovery and resource enforcement
  still need evidence from a qualified host. [Host audit](architecture/INITIAL_ENVIRONMENT_AUDIT.md)
- The privileged runtime and local API share a daemon. Guest credentials are
  issued per boot, and live rotation and periodic expiry remain pending.
  [Remaining security work](MASTER_REQUIREMENTS_MATRIX.md)
- Operator-supplied artifact digests establish content integrity. The project
  still needs a supported release lock and publisher signatures for its images.
  [Artifact qualification](deployment/ARTIFACT_QUALIFICATION.md)
- Routed networking supports a single fixed IPv4 pool per host. Port exposure,
  bandwidth controls and policy event collection remain pending.
  [Networking](architecture/NETWORK_IMPLEMENTATION.md)
- Disk files are sparse. Node admission can cap logical allocations, while the
  operator must plan physical capacity for machines, checkpoints and backups.
  [Storage design](architecture/STORAGE_DESIGN.md)
- Hosted scheduling provides basic lifecycle dispatch. Guest API forwarding,
  user roles, usage metering, billing, managed storage and failover remain pending.
  [Control plane](deployment/CONTROL_PLANE.md)
- The module namespace and final maintainer security contact are unresolved.
  Qualification, dependency review and release signing still need work.
  [Release readiness](RELEASE_READINESS.md)
