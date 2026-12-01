# Known limitations

Runstead is an early community release. Interfaces and deployment configuration may change before 1.0.

- Running machines requires a Linux x86-64 host with usable KVM, cgroup v2, and compatible host services. Software builds and simulated tests do not prove host compatibility or isolation.
- Operators provide and verify Firecracker, Jailer, the guest kernel, and guest root filesystem. Review the artifact and guest-image guides before trusting inputs.
- The PostgreSQL control plane, routed networking, backup and recovery, and hardening profiles are optional deployment paths. Validate the complete configuration on the hardware and network where it will run.
- Checkpoints and backups restore saved filesystem state; they do not live-migrate a running process or its memory. Cross-node recovery requires the source node to be fenced and can lose writes made after the latest completed backup.
- The host administrator remains trusted and can access or alter local workloads and data. A microVM is one layer of isolation, not a guarantee against every guest escape or host compromise.
- Runstead does not provide a managed hosted service, commercial support, or an availability or response-time SLA.

Read the [threat model](security/THREAT_MODEL.md), [security boundaries](security/SECURITY_BOUNDARIES.md), and deployment guides before using Runstead with untrusted workloads or important data.
