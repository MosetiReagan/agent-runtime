# API reference

The self-hosted daemon serves the [versioned OpenAPI contract](openapi.json)
over the configured Unix socket. Configure bearer authentication for tenant
operations. The runtime exposes machine lifecycle, guest execution and file
operations, stopped-file checkpoints, and optional [encrypted backups](../deployment/BACKUP_RESTORE.md).

Creation uses an `Idempotency-Key`. Start, stop, restart and delete use the
machine ID. Execution output streams as newline-delimited JSON on the execution
stream endpoint. Use `agent-runtime` for socket commands or the Python SDK in
`sdk/python`. See [runtime CLI](RUNTIME_CLI.md).
