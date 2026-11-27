# Backup and restore

Encrypted backups are available when the host configuration includes a protected
backup directory, a 32-byte binary key file with root-only permissions, and an
expiry period in hours.

```json
{
  "backups": {
    "root": "/var/lib/agent-runtime/backups",
    "key_file": "/etc/agent-runtime/backup.key",
    "retention_hours": 168
  }
}
```

Stop the machine before creating a backup. A guest that required forced stop may
replay its filesystem journal after restore. Use the returned backup ID to
restore it to a stopped machine with enough disk capacity.

```sh
agent-runtime machines stop MACHINE_ID
agent-runtime backups create MACHINE_ID
agent-runtime backups list MACHINE_ID
agent-runtime backups restore MACHINE_ID BACKUP_ID
agent-runtime machines start MACHINE_ID
```

A replacement machine must belong to the same tenant. Supply the original
machine ID as the last argument to `backups restore`. Restore authenticates the
metadata and all disk blocks before atomically replacing the destination file.
A checksum-protected local checkpoint uses a separate format.

Keep an off-host copy of the protected archive directory and preserve the key
separately. Backups expire at creation time plus `retention_hours` and the daemon
prunes expired archives on startup and hourly. Existing archives retain their
original expiry. To rotate the key, move the previous
path to previous_key_files and configure a new key_file. Keep older keys
until every required archive encrypted with them has expired or been migrated.
Set replica_root to a separate protected mounted directory for periodic copying.
A receiving node with the same key ring can restore a backup from that replica.
The disaster-recovery exercise still needs a qualified multi-node environment.
