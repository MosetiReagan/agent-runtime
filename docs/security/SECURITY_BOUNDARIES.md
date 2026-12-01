# Security boundaries

Runstead separates API authentication, host supervision, and guest execution, but the host remains trusted.

## Host services

The API gateway runs under a dedicated unprivileged account and connects to the supervisor over a protected Unix socket. Both services check the peer identity. The supervisor independently verifies tenant credentials and machine ownership before performing host operations.

The supervisor selects host paths, VMM identities, resource limits, and firewall policy from operator configuration. It has host-level authority and can access local workloads and data. Restrict access to the host, its configuration, service sockets, and signing keys.

## Guest execution

The supervisor starts Firecracker through Jailer with a per-machine UID, GID, storage directory, and cgroup. The guest agent accepts authenticated requests over vsock and limits file operations to the guest workspace. Guest commands execute inside the microVM and may run as root unless a restricted workload identity is configured.

Hosted guest access uses short-lived scoped capabilities. Routed guests use per-machine network namespaces and configured egress policy. Networking and hardening profiles are optional and require deployment-specific configuration and validation.

## Assurance limits

A microVM does not protect against every hypervisor, kernel, or host compromise. The host administrator can inspect or modify local workload data. Images, kernels, Firecracker/Jailer binaries, network rules, storage, credentials, and recovery procedures remain operator responsibilities.

Preflight and software tests do not establish isolation. Qualify the exact host, artifact set, guest image, and deployment profile. See [hardware requirements](../deployment/HARDWARE_REQUIREMENTS.md), [artifact qualification](../deployment/ARTIFACT_QUALIFICATION.md), and the [threat model](THREAT_MODEL.md).
