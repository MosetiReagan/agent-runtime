# Architecture decision records

These records retain the original decisions and explicitly identify superseded
assumptions rather than presenting historical implementation gaps as current.

1. **Superseded for hosted PostgreSQL.** M0 initially used only the Go standard
   library. The hosted database path now uses a pinned pgx driver behind a small
   fixed-SQL repository, with bounded separate connection pools. The module and
   license inventory records that deliberate dependency addition.
2. **Active.** Firecracker/KVM only. No Docker or QEMU-emulation fallback can
   satisfy VM qualification gates.
3. **Active.** Qualification is separate from provisioning. Doctor performs
   read-only checks plus a closed empty KVM descriptor; it does not configure a host.
4. **Active, narrowed verdict.** The diagnostic proof uses an operator-started
   dedicated jailed VMM and proves only boot/transport. Full profile qualification
   separately observes live jail, seccomp, cgroup, recovery and cleanup behavior.
5. **Active.** Filesystem persistence precedes advanced memory/device snapshots.
6. **Superseded.** The original statement that no durable store existed predates
   the implemented atomic-file repository and PostgreSQL migrations. PostgreSQL
   supports hosted state and optional namespaced node metadata; Redis is not required.
7. **Superseded.** The project/module names are Runstead and
   `github.com/MosetiReagan/runstead`. Compatibility aliases and signed-data
   identifiers are preserved as documented in [the rename record](../RENAMING.md).
8. **Superseded.** The original absence of an upstream release lock predates the
   reviewed Firecracker/Jailer v1.18.0 digest lock and qualified artifact reports.
   A rebuilt runtime or guest still needs its own artifact-bound qualification.
9. **Superseded implementation gap; distinction remains active.** Local hashes
   do not authenticate a publisher. Ed25519 manifest/descriptor signatures are
   implemented; explicit operator provenance review remains a separate requirement.
10. **Historical execution deferral.** An early increment deferred tests. Later
    software and KVM runs are recorded with their exact source/artifact scope;
    neither old nor new passing evidence is silently reassigned to changed code.
11. **Active.** Authorization is queried per request without a positive cache.
    Committed revocations affect subsequent authentications across replicas;
    already authenticated requests, short relay capabilities and durable jobs
    have separately documented lifetimes. HTTP admission and four database pools
    bound work before optimizing authentication caching.
12. **Active.** Disk allocation is reserved before growth. Confirmed size and
    reconciliation state are separate; an unknown outcome never releases capacity.
    Database changes use new digest-checked forward migrations.
