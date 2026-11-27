# Hardware qualification and M0 proof

Qualify each server individually under the intended authorized provisioning
identity. Linux x86-64, usable KVM API 12/KVM_CREATE_VM, cgroup v2 cpu/memory/pids
delegation, /dev/net/tun, Jailer-required capabilities and compatible local storage
are initial preflight requirements. Root provisioning is the first profile; VMMs
must drop to dedicated nonzero UIDs/GIDs. Actual guest boot is still mandatory.
Do not bypass provider virtualization restrictions or broaden device permissions.

```sh
make build
./bin/agent-runtime doctor --json --storage-path /approved/runtime-storage > doctor.json
python3 scripts/storage_probe.py --directory /approved/runtime-storage
python3 scripts/firecracker_proof.py --output preflight.json
```

## Reproducible jailed proof procedure (not executed on this host)

Use an operator-approved disposable virtualization host. Consult upstream release
policy/security advisories at execution time; select a matching supported static
Firecracker/Jailer release and record trusted published artifact digests. No upstream release version has been independently verified, selected or
qualified by this project. Previous draft version references were unsupported
and are withdrawn. No security dependency lock is claimed. Use trusted signed kernel/rootfs artifacts. An untested rootfs population helper is
available at scripts/build_guest_rootfs.sh; it requires a trusted existing userland
and does not make the image pipeline qualified.

The rootfs must contain Python with AF_VSOCK and start scripts/guest_vsock_echo.py
from /sbin/init or its init service. Kernel needs virtio block/vsock, ext4 and serial
console. Record reproducible image build inputs before calling image qualification
complete. A copied script alone is not a bootable image.

The following is an operator procedure, not an automatic installer. It creates
only a dedicated test jail/cgroup after prerequisites are manually approved.
Use trusted root-owned, non-symlink paths with no unprivileged-writable parents,
a reserved dedicated UID/GID with no other processes, and a unique test ID. Existing
host setup must already provide delegated cgroups with cpu/memory/pids enabled.

```sh
# Operator-set values: FC, JAILER, BASE, ID, UID_VM, GID_VM, CGROUP_PARENT,
# TRUSTED_KERNEL and TRUSTED_ROOTFS. BASE/FC/JAILER paths must be protected.
# ID is unique alphanumeric/hyphen; CGROUP_PARENT is a relative delegated path.
JAIL="$BASE/$(basename "$FC")/$ID/root"
install -d -m 0700 "$JAIL"
install -m 0400 "$TRUSTED_KERNEL" "$JAIL/kernel"
install -m 0600 "$TRUSTED_ROOTFS" "$JAIL/rootfs.ext4"
chown "$UID_VM:$GID_VM" "$JAIL/kernel" "$JAIL/rootfs.ext4"
"$JAILER" --id "$ID" --exec-file "$FC" --uid "$UID_VM" --gid "$GID_VM" \
  --chroot-base-dir "$BASE" --cgroup-version 2 --parent-cgroup "$CGROUP_PARENT" \
  --cgroup 'cpu.max=100000 100000' --cgroup 'memory.max=536870912' \
  --cgroup 'pids.max=128' --resource-limit 'no-file=256' \
  --resource-limit 'fsize=1073741824' -- --api-sock /api.sock
```

Run Jailer in a supervised terminal and keep its PID/process start identity. Do
not disable seccomp or use daemonize; arrange bounded console consumption rather
than an unbounded disk log. In another root operator terminal, after the API socket
appears, verify the VMM is under the intended nonroot identity/cgroup/Jailer scope.
No TAP/network is needed for this transport proof.

```sh
python3 scripts/firecracker_proof.py --boot --confirm-dedicated-jailed-vmm \
  --api-socket "$JAIL/api.sock" --vsock-socket "$JAIL/vsock.sock" \
  --staged-kernel "$JAIL/kernel" --kernel-sha256 "$TRUSTED_KERNEL_SHA256" \
  --staged-rootfs "$JAIL/rootfs.ext4" --rootfs-sha256 "$TRUSTED_ROOTFS_SHA256" \
  --output boot-proof.json
```

Staged paths must refer to exactly the /kernel and /rootfs.ext4 in that jail.
The tool applies a fixed 1-vCPU/256-MiB configuration and starts that VM only.
A matching random challenge echo verifies guest boot/transport; it does not prove
production authentication, network isolation or cleanup. Never target an existing
production VMM socket. No automatic VMM shutdown is provided: terminate only the
owned proof process, wait for its exit, then remove only that unique test jail and
empty owned cgroup after checking ownership. Preserve evidence first. Record
cleanup as a separate gate; do not claim it succeeded without inspection.

Remaining M0 gates: trusted images, actual jailed boot/vsock, storage guest
persistence and approved real-guest network feasibility. These examples are
unexecuted instructions, not passing acceptance evidence.
