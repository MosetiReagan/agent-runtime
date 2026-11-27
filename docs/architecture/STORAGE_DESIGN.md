# Storage design

The host verifies the configured base artifacts, then stages a private raw ext4
image for each machine. When supported by the storage filesystem, it reflinks
the base. Otherwise it copies the allocated data sparsely. The host fixes each
disk's virtual size to its requested `disk_gb` allocation. The guest extends the
mounted ext4 filesystem with `resize2fs` before readiness. Changing the
allocation or shrinking a filesystem after creation is unsupported.

Optional `max_disk_gb` limits the sum of machine allocations accepted by a node.
Sparse files and reflinks defer physical allocation. Size the host pool with
headroom for base images, checkpoints, backups, and other host data.

Checkpoints require a stopped machine and publish SHA-256 metadata after the disk
copy is durable. Restore verifies the size and digest before replacing the
original disk. Backups use authenticated AES-GCM records and a distinct derived
key per archive. Archive headers provide authenticated size and expiry metadata.
The format preserves sparse zero regions and leaves the original disk in place
if authentication fails. See [backup and restore](../deployment/BACKUP_RESTORE.md).

Filesystem persistence, capacity handling and restored disk contents still need
verification on a qualified host.
