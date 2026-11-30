# Control-plane database recovery

The PostgreSQL database owns authorization, quotas, placement reservations, job
leases, audit history, usage, billing delivery state and optional node metadata.
Guest disk backups do not back up this database. Keep database backups, guest
replicas, protected service configuration, signing/backup keys and recovery
instructions in separately protected storage. A database archive contains
sensitive authorization and customer metadata; encrypt it before off-host copy.

## Recovery objectives and backup

For a small self-hosted deployment, an initial operator policy is a **24-hour RPO
and 60-minute RTO**. These are proposed operating objectives, not measured product
guarantees. Choose tighter objectives before storing customer data if losing a
day of authorization, placement or usage history is unacceptable. A logical dump
can recover only to its consistent snapshot. It does not provide point-in-time
recovery; tighter RPO requires separately operated physical base backups and a
continuous, monitored PostgreSQL WAL archive, with its own exercised restore.

Stop all control-plane replicas and billing workers before the maintenance
backup below; stop node metadata writers too if they share this database.
Prevent automatic restarts during the maintenance window. Existing VMMs need
not be destroyed. Treat their unreported progress as state to reconcile later.
Use the intended protected libpq service files and a role that can read every
application table. Provision database roles, extensions and grants separately:
the archive deliberately excludes ownership and ACL restoration.

```sh
umask 077
export PGSERVICEFILE=/etc/agent-runtime/pg_service.conf
export PGPASSFILE=/etc/agent-runtime/pgpass
python3 scripts/database_backup.py backup runstead-source /protected/backups/runstead-new
```

The destination must be new. It contains a custom-format `database.dump` and
private `manifest.json` recording its SHA-256, schema migration hashes, table
counts and observation time. Quiescing writers makes the extra inventory
comparison meaningful. Authenticate the manifest with an approved signature or
authenticated backup catalog, encrypt the directory, copy it off-host, and verify
the stored copy. A checksum file beside an archive does not authenticate origin.
Monitor backup age and failed copies. Keep multiple generations and exercise
restores after schema upgrades. Preserve PostgreSQL configuration and the
separate role/grant provisioning record without exposing role passwords.

## Restore while isolated

1. Record incident start, selected backup time and the expected RPO. Keep every
   control-plane replica, scheduler and billing worker stopped. Block node and
   public ingress to the recovery environment; do not point production DNS at it.
2. Provision a compatible PostgreSQL major version and an empty target database
   on isolated storage. Recreate the intended service role and grants. Configure
   a distinct protected libpq service, such as `runstead-restore`.
3. Retrieve the approved encrypted backup, authenticate its manifest through the
   independent trusted channel, decrypt on protected storage, and restore:

   ```sh
   python3 scripts/database_backup.py restore runstead-restore \
     /protected/backups/runstead-new --confirm-isolated
   bash scripts/migrate.sh apply runstead-restore
   ```

   The tool refuses the source service name, mismatched archive digest and
   populated public-table targets. Restore is one transaction with stop-on-error.
   Its successful result is `RESTORED_ISOLATED`; it never activates any service.
4. Validate migration digests and recovered organizations, key expiry/revocation,
   memberships, quotas, machines, reservations, job leases, fenced source nodes,
   usage, audit records and undelivered billing events. Reconcile with each node's
   durable records. Never re-enable a fenced source as a side effect of recovery.
   Keep capacity reservations for unknown resize outcomes.
5. A database restore can resurrect a key revoked after the backup and can replay
   an outbox event delivered after that snapshot. Reapply post-backup revocations
   and membership removals from the incident record; rotate uncertain credentials.
   Require the billing receiver to deduplicate the stable source + usage-event ID
   for at least the maximum backup retention/replay window. Preserve billing source
   identity and sequence state; do not renumber restored events.
6. Start one control-plane replica with billing delivery still disabled and node
   ingress restricted. Check readiness and reconciliation before admitting public
   traffic. Review queued/leased jobs before resuming dispatch. Enable the billing
   worker only after receiver deduplication and usage reconciliation pass.
7. Record activation time, actual data-loss interval, restore/reconciliation time,
   checks, operator and failures. Retain the isolated source until incident review.

## Automated restore drill

```sh
python3 scripts/verify_database_restore.py --output .artifacts/restore-drill.json
```

This creates two private disposable databases, exercises the hosted API, backs
up one database and restores the other, compares **all table contents**, checks
authorization revocation, fencing, audit and outbox state, rejects tampering and
nonempty targets, and reapplies migration digest checks. It contacts no production
node or billing receiver. The fixture duration is not a production RTO or an
independent-operator result. Repeat with representative production data volumes,
the real encrypted backup store and an operator other than the author before
claiming operational readiness.
