# Architecture decisions

These decisions describe current project boundaries and operational assumptions.

1. **Firecracker and KVM are required.** Container or QEMU emulation is not a substitute for microVM qualification.
2. **Preflight is separate from qualification.** Doctor checks host and configuration prerequisites; it does not boot a guest or prove isolation.
3. **Filesystem persistence comes first.** Checkpoints and backups preserve filesystem state. Live process-memory migration is outside the current scope.
4. **Artifact identity matters.** A qualification result applies to the exact source, runtime, guest, and hypervisor inputs tested. Rebuilding an artifact requires new evidence.
5. **Publisher trust is explicit.** Local hashes detect content changes but do not establish who published an artifact. Verify manifests and signatures against trusted keys.
6. **Authorization remains scoped.** Requests check tenant ownership and role, while short-lived capabilities and durable operations have their own lifetimes.
7. **Disk capacity is reserved before growth.** Confirmed size and reconciliation state remain distinct; an unknown resize outcome must not release capacity.
8. **PostgreSQL is optional for a standalone node.** The standalone runtime can use local metadata; the hosted control plane uses PostgreSQL for shared tenant and placement state.
