# Experimental PostgreSQL control-plane source

`control-plane/migrations/001_initial.sql` defines organizations/users/memberships,
API keys, nodes/quotas/machines, audit, usage, images and billing-outbox tables.
It has not been applied or database-tested. Schema existence does not implement
hosted features. `internal/controlplane` contains a psql repository using fixed SQL
and quoted variables plus a restricted Unix HTTP daemon; hosted provisioning,
registration/RBAC/user APIs, metering/billing and image/storage services are absent.

Configure a protected libpq service (`PGSERVICEFILE`, `PGPASSFILE`), TLS verification
and least-privilege DB role manually. No database passwords are accepted as CLI
arguments by the adapter. The operator service name must be a validated identifier.
Migration execution requires explicit operator action with backups/change approval.
A serializable placement method locks quotas and uses node SKIP LOCKED reservation;
it still needs retry, idempotency replay/release and durable remote dispatch logic.

Compose provides supporting PostgreSQL only. Its image tag is a provisional
unreviewed example, not a qualified/pinned production image. Replace with an
independently verified supported digest before deployment. Create its password
secret outside Git; no default password is shipped. Do not expose DB remotely.
No hosted runtime availability or independent clean installation is claimed.
