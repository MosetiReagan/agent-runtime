# Host/guest protocol

The M0 Python echo is EXPERIMENTAL:
fixed service port 1024, bounded line length, deadlines, version prefix and a
random challenge. It proves transport when actually run in a guest, not identity,
confidentiality, tenant authorization, command execution or replay resistance.

The runtime guest agent serves versioned HTTP over vsock port 1024. It
authenticates requests with short-lived tokens derived from a per-boot secret. The host sends
the bootstrap record on a separate read-only virtio block drive. The guest
reads it before announcing readiness. Host provisioning does not parse or
modify the guest root filesystem to deliver the token. The listener accepts
connections from the host CID and supports connection deadlines.

The guest supports readiness, exec, cancellation, output streaming, workspace
file operations and shutdown. Workspace operations resolve each component from a
directory descriptor without following symlinks. Uploads replace the destination
only after staging and syncing the file. The host routes authenticated guest
requests within the requesting tenant and returns structured errors.

The Python client can submit with `start_execution` and read events with
`stream_execution`, or combine the two with `exec_stream`. The stream ends
with an exit event that reports the terminal state and exit code.
The default rotation window is ten minutes with one minute of clock tolerance around transitions.
Guest boot, transport interoperability, and credential lifecycle qualification
remain pending.
