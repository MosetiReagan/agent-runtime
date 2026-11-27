# Project status

The development host's recorded audit could not open KVM for guest provisioning.
The implementation is experimental and qualified-host acceptance is open.
[Host audit](architecture/INITIAL_ENVIRONMENT_AUDIT.md)

## Self-hosted runtime

The packaged service separates the unprivileged gateway from the root
supervisor. The supervisor verifies the gateway peer, tenant authorization
and machine ownership. Lifecycle operations use per-machine locks, a persisted
operation journal and idempotency keys. Local metadata uses atomic files or
PostgreSQL. Mutating API requests produce a durable audit record.

Firecracker starts from pinned image artifacts and a read-only bootstrap drive.
The runtime supports expiring guest credentials, a configurable workload
account, fixed-size and growing disks, stopped checkpoints, and encrypted
backups with old-key reads and replica storage. IPv4 routing supports optional
source-restricted port publication, traffic limits and policy logging.

## Hosted control plane

PostgreSQL stores tenant users, roles, keys, node enrollment, resource quotas
and operation leases. The control plane dispatches lifecycle and disk growth,
relays scoped guest traffic, publishes signed images and accepts running-time
reports. Billing deliveries use an idempotent signed outbox. Node recovery uses
a previously fenced source and an authenticated backup on the destination.

## Distribution and evidence

The repository includes Debian and RPM recipes, an SPDX package inventory,
manifest signing and activation, a Firecracker release lock, coordinated
database migrations and a reproducibility check. Integration and acceptance
checks remain deferred. [Verification record](TEST_EVIDENCE.md) and [requirements matrix](MASTER_REQUIREMENTS_MATRIX.md)
