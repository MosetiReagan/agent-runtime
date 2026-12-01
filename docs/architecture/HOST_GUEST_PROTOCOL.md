# Host/guest protocol

The production guest agent serves versioned HTTP over vsock port 1024. It authenticates requests with short-lived credentials derived from a per-boot secret. The host sends the bootstrap record on a separate read-only virtio block drive; the guest reads it before announcing readiness.

The agent supports readiness checks, command execution, cancellation, output streaming, workspace file operations, and shutdown. Workspace paths are resolved without following symlinks. Uploads stage and sync a replacement before publishing it. The host routes authenticated guest requests within the requesting tenant and returns structured errors.

The Python client can submit work with start_execution and read events with stream_execution, or use exec_stream for both. Streams end with an exit event containing the terminal state and exit code.

The host's Python vsock echo is a separate diagnostic probe. It can show that a challenge reached a guest and returned, but it does not prove production authentication, confidentiality, tenant authorization, command execution, or replay resistance. Qualify boot, transport, and credential lifecycle on the exact host and guest artifacts used in deployment.
