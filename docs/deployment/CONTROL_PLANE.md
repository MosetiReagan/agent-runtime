# Experimental PostgreSQL control plane

Apply the migrations in `control-plane/migrations` in order using the
operator's protected libpq service and `ON_ERROR_STOP`. The runtime uses fixed SQL
through bounded pgx connection pools. Keep database credentials in the libpq
service and password files, and use a service role limited to the runtime schema.

The package includes `agent-runtime-control-plane.service` and creates the
`agent-runtime-control` account through its sysusers definition. Place the
config in `/etc/agent-runtime/control-plane.json`, the libpq service file in
`/etc/agent-runtime/pg_service.conf`, and the owner-only password file in
`/etc/agent-runtime/pgpass`. Apply the migrations using the intended database
role before starting the service. The authenticated `/v1/readiness` checks the
current schema. [Socket configuration](../../configs/control-plane.example.json)

The control-plane process can serve a private Unix socket behind a trusted HTTPS
proxy or bind directly with a certificate and key.

```json
{
  "listen": "192.0.2.20:8443",
  "tls_certificate": "/etc/agent-runtime/control-plane.crt",
  "tls_key": "/etc/agent-runtime/control-plane.key",
  "postgres_service": "agent-runtime",
  "admin_sha256": "REPLACE_WITH_SHA256_OF_ADMIN_TOKEN"
}
```

Provision an organization and quota with the administrator token. Register
the SHA-256 digest of a high-entropy tenant token and record its expiry. Enroll
each node with its own token digest, CPU capacity and memory capacity.

| Method | Endpoint | Body |
|---|---|---|
| POST | `/admin/organizations` | `id`, `name` |
| PUT | `/admin/organizations/{org}/quota` | `max_cpu`, `max_memory_mb`, `max_machines` |
| POST | `/admin/organizations/{org}/keys` | `id`, `sha256`, `expires_at` in RFC 3339 |
| DELETE | `/admin/organizations/{org}/keys/{key}` | Empty |
| POST | `/admin/nodes` | `id`, `sha256`, `total_cpu`, `total_memory_mb` |
| GET | `/admin/nodes` | Empty |
| DELETE | `/admin/nodes/{node}` | Empty. Disables placement and dispatch. |
| POST | `/admin/nodes/{node}/credentials` | `previous_sha256`, `sha256`; preserves enabled state, endpoint and capacity |

Set the host agent's optional `hosted` section. Its root-only token file holds
the original token whose digest was registered for that node. A node connects
outbound and needs HTTPS access to the control plane.

```json
{
  "hosted": {
    "url": "https://control.example.org:8443",
    "node_id": "node-1",
    "token_file": "/etc/agent-runtime/hosted-node.token"
  }
}
```

A tenant can create, list, inspect, start, stop, restart and delete machines through
`/v1/machines`. Mutation requests return the machine and use HTTP 202 when
queued. Poll `/v1/machines/{id}/operations` until the new operation reports
`SUCCEEDED` or `FAILED`, then confirm the machine state. A queued lifecycle job
leaves the previous machine state visible until completion; `RUNNING` alone
does not establish that a queued restart finished. A create requires an
`Idempotency-Key`. Delete releases the placement reservation only after its
node reports completion. A disabled or offline node's jobs stay pinned to it,
and a lost response can be retried without allocating a second machine.

### Hosted guest access

For hosted execution, file operations, checkpoints and backups, register the
node gateway's HTTPS origin in the node's optional enrollment field
`endpoint`. Set `listen`, `tls_certificate`, and `tls_key` on its unprivileged
gateway. Provision an Ed25519 key pair and set `relay_signing_key` on the control
plane and `relay_public_key` on the enrolled supervisor. The private signing key
stays with the control plane.

```sh
umask 077
openssl genpkey -algorithm ED25519 -out relay-signing.pem
openssl pkey -in relay-signing.pem -pubout -out relay-public.pem
```

The control plane authorizes each tenant before issuing a 30-second capability.
The supervisor checks the signature, target node, method, route, query, and body
digest and allows each capability once per supervisor lifetime. Lifecycle is
dispatched through the job queue. Availability and security checks await the
intended infrastructure.

Nodes reconcile hosted machine state with monotonic local generations. Running
time is accumulated in node metadata and reported as a cumulative total. The
control plane records each new CPU and memory allocation interval once and adds
it to the billing outbox. During an outage the node continues recording local
state. A later report can include elapsed running time from the outage.

### Users, roles and billing

Use the administrator token to create accounts through `POST /admin/users`
with an ID and subject. The organization bootstrap token can assign a user
through `PUT /v1/organization/members/{id}` and register a user-bound token
digest through `POST /v1/organization/keys`. Owners manage memberships and
keys. Administrators can read members and usage. All roles can use that
organization's machines. Disabling a user or removing the membership invalidates
the bound credentials. The administrator can inspect compute, organization and
user inventory at `/admin`.

The usage endpoint returns CPU-millisecond and memory-MiB-millisecond totals
over an RFC 3339 range grouped by currency. Rate windows are set through
`POST /admin/organizations/{id}/tariffs` for future effective timestamps.
Usage before a tariff is retained with no price. A usage record's observed
period end selects its tariff.

To deliver usage to a billing provider, configure the optional HTTPS receiver
and share a protected 32-byte HMAC key. The control plane posts to
`/v1/runtime-usage` at that origin. Verify the hexadecimal SHA-256 HMAC of the
idempotency key, a newline and the exact JSON body. Deduplicate by the
`Idempotency-Key` header and return 2xx only after storing the event.

```json
{
  "billing": {
    "source": "runtime-primary",
    "url": "https://billing.example.org",
    "key_file": "/etc/agent-runtime/billing.key"
  }
}
```

### Managed images

Set `images.directory` and `images.publisher_key` on the control plane. Name
each protected raw ext4 blob by its SHA-256 followed by `.ext4`. Sign the image
descriptor with `runstead artifacts image-sign` and submit it to
`POST /admin/images`. An optional organization ID limits visibility to that
tenant. Tenant clients can inspect and fetch approved images through
`/v1/images` and `runstead artifacts image-fetch`.

On an enrolled node, set `hosted.images.cache` and
`hosted.images.publisher_key`. When a job selects a name outside its built-in
templates, the worker checks the assigned image's signature and scope, stages the
blob by digest, and writes its index before provisioning. The approved node
kernel and hypervisor are reused. Select a fresh image name for each release
that changes published bytes.

### Disk admission and recovery

Set `total_disk_gb` when enrolling a bounded compute node and `max_disk_gb`
when defining an organization quota. Disk growth uses
`PATCH /v1/machines/{id}/disk` and an optional `Idempotency-Key`. The
control plane reserves the increased allocation before queuing the node job.

To recover a lost machine, fence the source host through the operator's
infrastructure and disable its enrollment. Mount the encrypted replica and
provision its backup keys on the destination. An administrator can then call
`POST /admin/machines/{id}/recover` with an `Idempotency-Key` and the source
and destination node IDs, `backup_id`, `source_fenced: true`, and a
`fencing_reference` identifying the completed external action. The node
restores the archived filesystem before starting the guest. Keep the old node
offline until its stale guests have been decommissioned. Rejoin it with a new
node identity and separate ownership state.

Use the migration runner to review or apply the numbered SQL files. It holds a
PostgreSQL advisory lock while applying them.

```sh
bash scripts/migrate.sh plan agent-runtime
bash scripts/migrate.sh apply agent-runtime
```


## Admission, pools and revocation

Tenant requests have 16 inflight slots, node coordination 8, administration 4
and relayed guest traffic 4;
there is no HTTP waiting queue. Per-source token buckets allow 10 requests/second
with burst 40 for tenants, 100/400 for nodes and 20/100 for administrators. Each
lane stores at most 4096 source buckets. `Retry-After: 1` accompanies 429/503
admission rejection. The separate database pools permit 16 tenant, 8 node,
4 admin, 4 relay and 4 background connections (36 total per control-plane process).
Budget PostgreSQL capacity across **all** replicas, optional node metadata
processes, maintenance and recovery clients. Node coordination capacity cannot be
borrowed by invalid public-token floods.

Pool acquisition waits at most 250 ms; each operation has a 10-second parent
budget and PostgreSQL statement timeout. Request cancellation reaches database
reads/writes. Accepted operations retain durable intent and reconcile using their
own bounded lifecycle. SQL values are bound parameters; PostgreSQL errors are
mapped to sanitized structured conflict/input/timeout responses.

The default source identity is the socket peer; forwarding headers are ignored.
Configure `trusted_proxies` as explicit CIDRs only when a controlled HTTP proxy
appends trustworthy `X-Forwarded-For` information. The parser walks the chain from
the trusted peer toward the first untrusted address. A shared Unix socket uses a
single local source bucket; plan proxy transport/capacity accordingly.

A bounded 10,000-node digest prefilter prevents arbitrary public tokens from
consuming the reserved node lane merely by selecting an internal URL. It refreshes
from PostgreSQL every five seconds and updates locally on enrollment, rotation or
disable. Newly enrolled/rotated credentials may take up to five seconds to enter
another replica's lane. Every admitted node operation still verifies the current
digest and enabled state in PostgreSQL; a stale prefilter entry never authorizes
work or delays effective revocation. Administrator digests are checked before
reserving admin capacity.

Authentication is not cached. A committed key revocation or membership change
is visible to the next authentication query on any replica, with the limits on
already accepted work described in [rotation](../operations/CREDENTIAL_ROTATION.md).
[Metrics](../operations/MONITORING.md) expose pool waits, usage and admission
rejection. [Database recovery](CONTROL_PLANE_RECOVERY.md) must be qualified
separately from guest-disk restore.

## Disk allocation and confirmation

The `disk` object reports `requested_gb`, `reserved_gb`, last successfully
`confirmed_gb` (or null when unknown), and `resize_state`: `IDLE`, `PENDING`, or
`RECONCILIATION_REQUIRED`. `resources.disk_gb` retains its admitted-allocation
meaning for compatibility. It is not proof of filesystem expansion. A failed or
lost resize response retains the whole reservation and the last confirmation;
it does not mark a still-running guest as failed merely because a resize is
ambiguous. Only an authenticated successful result or a current node observation
confirming the requested size clears reconciliation. Retry the same target;
changed targets conflict while reconciliation is pending. Deletion releases the
reservation only after confirmed cleanup. Migration 010 preserves unknown legacy
resize outcomes and never edits the applied migration files.
## Worked local bootstrap

The following uses a packaged installation and an existing PostgreSQL service.
Use a database administrator to create a dedicated `runstead` database owner
and database, and configure the server for SCRAM or certificate authentication.
The migration owner needs schema DDL privileges; the service identity must have
only the runtime database privileges it needs. Run migrations with the approved
migration identity before starting the service. Do not grant a global database
superuser to the HTTP process.

Create `/etc/agent-runtime` root-owned and non-writable by service users
(0755, with private permissions on individual files). Write these files with a protected editor rather
than putting a password in a process argument or shell history:

```ini
# /etc/agent-runtime/pg_service.conf; root:agent-runtime-control, mode 0640
[runstead]
host=database.example.org
port=5432
dbname=runstead
user=runstead
sslmode=verify-full
sslrootcert=/etc/agent-runtime/database-ca.pem
passfile=/etc/agent-runtime/pgpass
```

The password file contains one libpq entry,
`database.example.org:5432:runstead:runstead:YOUR_GENERATED_PASSWORD`.
Make it owned by `agent-runtime-control`, mode 0600; its parent must not be
writable by that service account. Escape colon/backslash characters using
libpq's password-file convention. `verify-full` requires a matching server name
and an operator-approved CA. For a private local Unix socket use an explicit
`host=/var/run/postgresql`, matching peer/SCRAM policy and appropriate filesystem
permissions; do not copy a remote TLS policy onto a Unix-socket connection.

Generate the administrator token and JSON without exposing the token on command
lines, and create a private curl header file:

```sh
sudo systemd-sysusers /usr/lib/sysusers.d/agent-runtime.conf
sudo install -d -o root -g root -m 0755 /etc/agent-runtime
sudo python3 - <<'BOOTSTRAP'
import hashlib, json, os, pathlib, secrets
os.umask(0o077)
token = secrets.token_hex(32)
root = pathlib.Path('/root')
with (root/'runstead-admin.token').open('x') as file: file.write(token)
with (root/'runstead-admin.headers').open('x') as file:
    file.write('Authorization: Bearer '+token+'\n')
config = {'socket':'/run/agent-runtime-control/api.sock',
          'postgres_service':'runstead',
          'admin_sha256':hashlib.sha256(token.encode()).hexdigest()}
with pathlib.Path('/etc/agent-runtime/control-plane.json').open('x') as file:
    json.dump(config,file,indent=2); file.write('\n')
BOOTSTRAP
sudo chown root:agent-runtime-control /etc/agent-runtime/control-plane.json
sudo chmod 0640 /etc/agent-runtime/control-plane.json
sudo -u agent-runtime-control env PGSERVICEFILE=/etc/agent-runtime/pg_service.conf \
  PGPASSFILE=/etc/agent-runtime/pgpass \
  bash /usr/lib/agent-runtime/migrate.sh apply runstead
sudo systemctl enable --now agent-runtime-control-plane.service
sudo curl --fail --unix-socket /run/agent-runtime-control/api.sock \
  --header @/root/runstead-admin.headers http://localhost/v1/readiness
```

If the runtime role is separate from the migration owner, apply schema migrations
with the protected migration service and verify the runtime grants before start.
The shipped unit explicitly sets `PGSERVICEFILE` and `PGPASSFILE` to these paths.
The daemon reads its JSON as the service user, so root-only 0600 JSON is not a
working packaged configuration. Keep administrator and signing secrets readable
only by their intended service/operator identity. Use protected JSON request
files and the private header file with the API table above to create an
organization, quota, expiring tenant key and enrolled node, then verify tenant
isolation before exposing the listener. [Capacity](../operations/CAPACITY.md).
