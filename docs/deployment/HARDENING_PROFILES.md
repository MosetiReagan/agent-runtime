# Execution and host hardening profiles

The default guest service runs guest commands as root inside the microVM. Use it only when that behavior matches the workload and trust model.

The optional restricted guest profile files under deployments/systemd/profiles provide a non-root workload account, protected home and temporary paths, and systemd restrictions. The guest agent still needs in-guest root for bootstrap networking, filesystem growth, and starting command processes with the configured workload identity. To use a restricted profile, update the guest image, sign it through your publisher process, and configure the trusted artifact manifest. These examples are not installed automatically.

Before using a restricted profile, validate the exact guest image and host combination. Check command UID/GID, writes outside permitted paths, setuid behavior, bootstrap token access, uploaded-file ownership, DNS, allowed and denied network traffic, filesystem growth, checkpoint and backup restore, restart, and shutdown.

The host supervisor requires root and its configured namespace, cgroup, identity, and network capabilities. The optional host capability audit and bounded candidate files are starting points for a dedicated test host; they are not production drop-ins. Do not remove capabilities or device access until the required lifecycle, networking, resize, and recovery behavior has been tested on the target host.

See [hardware requirements](HARDWARE_REQUIREMENTS.md), [security boundaries](../security/SECURITY_BOUNDARIES.md), and the [threat model](../security/THREAT_MODEL.md).
