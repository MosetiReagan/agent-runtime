# API and diagnostic errors

The public API attaches an `X-Request-ID` header. Structured failures include
`code`, `message`, and `request_id`. Operators can match request IDs to local
diagnostics. [OpenAPI contract](openapi.json)

| HTTP status | Examples |
|---|---|
| 400 | `INVALID_CREATE_REQUEST`, `INVALID_PAGINATION`, `INVALID_GUEST_REQUEST` |
| 401 | `UNAUTHORIZED`, `INVALID_CAPABILITY` |
| 403 | `FORBIDDEN` for a role or administrative credential |
| 404 | `NOT_FOUND` for unknown or cross-tenant resources |
| 409 | `IDEMPOTENCY_CONFLICT`, `PROVISIONING_FAILED`, `TENANT_QUOTA`, `CHECKPOINT_DELETE_FAILED` |
| 429 | `RATE_LIMITED` on the local API or guest capacity |
| 502 or 503 | `GUEST_ERROR`, `AUDIT_UNAVAILABLE`, `DATABASE_OPERATION_FAILED`, `NODE_CAPACITY` |

`doctor` exits 0 when preflight is supported, 1 when unsupported or output
fails, and 2 on invalid arguments. The Firecracker proof exits 0 when the
challenge succeeds, 1 on a failed attempt, and 2 when blocked or misconfigured.
The artifacts verifier exits 0 for verified content, 1 for invalid inputs or
I/O failures, and 2 on invalid usage.
