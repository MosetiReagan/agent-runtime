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
