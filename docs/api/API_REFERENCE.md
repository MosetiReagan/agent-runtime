# API reference

The self-hosted daemon serves the [versioned OpenAPI contract](openapi.json)
over the configured Unix socket. Configure bearer authentication for tenant
operations. The runtime exposes machine lifecycle, guest execution and file
operations, stopped-file checkpoints, and optional [encrypted backups](../deployment/BACKUP_RESTORE.md).

Creation requires an `Idempotency-Key`. Start, stop, restart, and delete accept
one for safe replay. A replay respects the recorded error for a failed create.
Local `PROVISIONING_FAILED` responses include the allocated `machine_id` so an
operator can inspect, retry, or destroy the failed machine. The Python SDK
exposes it as `RuntimeErrorResponse.machine_id`.
Hosted creation and lifecycle operations may return HTTP 202 with a queued job.
Poll machine state before using a guest.

`GET /v1/machines` returns machines in ascending ID order. `limit` defaults to
100 and accepts 1–500. Supply the returned `next_cursor` as `after` until the
cursor is empty. The CLI and SDK list helpers follow all pages. The Python SDK
also exposes `machines.list_page()`.

Execution output streams as newline-delimited JSON ending with an exit event.
Filesystem checkpoints can be created, restored, or deleted while the machine
is stopped. A machine created with `discard_disk_on_stop` uses a fresh disk
after each stop and start. Set `persistence` to false with this explicit
policy. [Storage design](../architecture/STORAGE_DESIGN.md)

Python retries non-streaming GETs once by default after a transport error
or an HTTP 502, 503, or 504. Supply `read_retries=0` to disable retries.
Streaming requests and mutations are sent once. HTTP errors expose the server
code and request ID when provided. [Runtime CLI](RUNTIME_CLI.md)
