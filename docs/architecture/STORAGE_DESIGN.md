# Storage design

Status: EXPERIMENTAL scratch feasibility probe only. Runtime disks/checkpoints,
quotas, persistence, encryption and restore authorization are NOT_IMPLEMENTED.

Plan immutable content-addressed base artifacts with verified signed provenance,
private per-machine raw writable ext4 disks and ownership metadata. SHA-256
comparison checks supplied content integrity, not publisher authenticity. Use
filesystem reflinks only after an actual FICLONE-capability test; otherwise use
bounded full copies. Firecracker raw disks do not directly consume qcow2 layering.
Sparse files are not quota enforcement. Require preallocated bounded disks or
filesystem quotas with host headroom/admission accounting.

Filesystem checkpoints require stopped guests or implemented quiescence, durable
fsync, atomic publication and tenant-scoped metadata (ID, size, digest, ancestry,
schema, state). Verify integrity and authorization before restore to a stopped
machine. Never call a disk copy a memory/device-state snapshot. Backup needs
encryption, key rotation, authenticated transport, retention and restoration tests.

The scratch probe uses private files, tests cp --reflink=always without claiming
full-copy fallback is CoW, changes a private copy, checks base integrity, detects
corrupted checkpoint-copy bytes and cleans its temporary directory. It does not
implement the planned storage engine or prove guest persistence/crash consistency.
