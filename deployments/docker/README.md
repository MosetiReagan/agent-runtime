# Supporting PostgreSQL example

This Compose file runs only PostgreSQL; it does not substitute for microVM
isolation. The image is pinned to a PostgreSQL 16.15 registry index digest.
The software database fixture used PostgreSQL 16.15 directly; this container
itself needs separate deployment qualification.

For a new local setup, generate the password in a private file without replacing
an existing credential:

```sh
cd deployments/docker
(umask 077; set -o noclobber; openssl rand -hex 32 > postgres-password.txt)
docker compose up -d
```

The file is ignored by Git and mounted through the Compose secret definition.
Keep it owner-only and off command lines, environment dumps and public logs.
PostgreSQL binds only loopback. Configure protected libpq service/password files
for Runstead, apply its migrations with the intended role, and define separate
backup/restore and credential-rotation procedures before hosted use.

Update the reviewed image version and immutable digest together and rerun the
application/restore checks. `restart: unless-stopped` is an availability aid,
not a database backup. [Database recovery](../../docs/deployment/CONTROL_PLANE_RECOVERY.md)

## Migration and verification from the host

Wait for `docker compose ps` to report PostgreSQL healthy. Install host PostgreSQL
client tools, then create owner-only libpq service/password files for
`127.0.0.1:5432`, database/user `agent_runtime`, using the same private password
file value. The Compose container has neither Runstead binaries nor its
migration scripts. From the repository root, run:

```sh
PGSERVICEFILE=/protected/pg_service.conf PGPASSFILE=/protected/pgpass \
  bash scripts/migrate.sh plan runstead-local
PGSERVICEFILE=/protected/pg_service.conf PGPASSFILE=/protected/pgpass \
  bash scripts/migrate.sh apply runstead-local
make verify
```

`make verify` creates its own disposable PostgreSQL fixture for tests; it does
not certify, migrate or erase the Compose database. Run the configured control
plane and its authenticated readiness/tenant workflow separately against the
Compose service. Stop it with `docker compose down`; adding `--volumes` destroys
the database volume and is only appropriate after an explicit retention decision.
