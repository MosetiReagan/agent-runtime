# Hardware requirements and host qualification

Runstead runs guests on Linux x86-64 with Firecracker and KVM. Qualify each host under the identity and service configuration that will run it.

## Host requirements

- Usable KVM access through the host kernel and /dev/kvm.
- cgroup v2 with delegated CPU, memory, and PID controllers, plus kernel pidfd support.
- A root-managed supervisor and dedicated non-root identities for Firecracker processes.
- systemd 254 or later when using the packaged host service.
- Compatible local storage with capacity for guest disks, checkpoints, and configured backups.
- A matching Firecracker and Jailer pair, plus a trusted Linux kernel and ext4 guest image containing the Runstead guest agent.
- For routed networking, the required network administration tools and /dev/net/tun access.

The operator supplies guest images, kernels, Firecracker, and Jailer. Verify their provenance and digests before configuring the host. See [artifact qualification](ARTIFACT_QUALIFICATION.md) and [guest image inputs](../../images/base/README.md).

## Preflight

Run the read-only preflight using the storage path and host configuration intended for the service:

    runstead doctor --json --storage-path /var/lib/agent-runtime --host-config /etc/agent-runtime/host.json

Doctor checks host compatibility and configuration. It does not boot a guest or prove isolation, networking, restart behavior, or production readiness.

## Qualification

Use a dedicated test host with disposable workloads. Follow [software and deployment qualification](../QUALIFICATION.md) for the local, routed, and hosted profiles. Keep raw host reports and logs in protected operator storage; do not commit machine-specific evidence to the project.

Never disable seccomp, cgroups, Jailer, or host access controls to make a test pass. Do not broaden device permissions or run qualification against a production guest.
