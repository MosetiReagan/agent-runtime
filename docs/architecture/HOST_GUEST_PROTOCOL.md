# Host/guest protocol

Status: production protocol NOT_IMPLEMENTED. M0 Python echo is EXPERIMENTAL:
fixed service port 1024, bounded line length, deadlines, version prefix and a
random challenge. It proves transport when actually run in a guest, not identity,
confidentiality, tenant authorization, command execution or replay resistance.

Planned protocol: restricted vsock channel, major/minor negotiation, bounded
length-prefixed messages (initial proposed ceiling 1 MiB), per-request identifiers,
short-lived per-machine authenticated credentials, per-boot nonce, deadlines,
bounded output buffers/backpressure and structured errors. CID alone is not
identity. Bootstrap credential delivery and cryptographic protocol need review;
use established cryptographic components rather than custom crypto.

Guest operations: health/readiness, exec/cancel, output chunks, file upload,
download/list/delete and graceful shutdown. Bind execution IDs to machine/tenant
and process groups. Validate guest paths with race-resistant descriptor-relative
resolution, reject traversal/symlink escape and limit environment/output/file size
and concurrency. No host-control, arbitrary host paths or host network RPC exists.
No production protocol frame/auth/timeout test suite exists yet.
