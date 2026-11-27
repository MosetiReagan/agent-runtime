# Host/guest protocol

The M0 Python echo is EXPERIMENTAL:
fixed service port 1024, bounded line length, deadlines, version prefix and a
random challenge. It proves transport when actually run in a guest, not identity,
confidentiality, tenant authorization, command execution or replay resistance.

The runtime guest agent serves versioned HTTP over vsock port 1024. It
authenticates each request using a per-boot random bearer token. The host sends
the bootstrap record on a separate read-only virtio block drive. The guest
reads it before announcing readiness. Host provisioning does not parse or
modify the guest root filesystem to deliver the token. The listener accepts
connections from the host CID and supports connection deadlines.

Guest operations: health/readiness, exec/cancel, output chunks, file upload,
download/list/delete and graceful shutdown. Bind execution IDs to machine/tenant
and process groups. Validate guest paths with race-resistant descriptor-relative
resolution, reject traversal/symlink escape and limit environment/output/file size
and concurrency. No host-control, arbitrary host paths or host network RPC exists.
Guest boot, transport interoperability, and credential lifecycle qualification
remain pending.
