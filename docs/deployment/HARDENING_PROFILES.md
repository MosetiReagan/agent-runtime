# Execution and host hardening profiles

The original `agent-runtime-guest.service` is the **privileged-computer** profile:
commands intentionally execute as root inside the microVM. It is appropriate
only when the product promises a full disposable or persistent Linux computer.
The recorded dev.5 qualification used that profile. It does not establish
restricted workload confinement.

For constrained workloads, `deployments/systemd/profiles` supplies an explicit
restricted guest unit, sysusers definition and workspace tmpfiles definition.
Copy the sysusers and tmpfiles files into the trusted guest's `/etc/sysusers.d`
and `/etc/tmpfiles.d`; reserve UID/GID 1000 or select an unused dedicated ID in
both definitions. Install the restricted unit as
`/etc/systemd/system/agent-runtime-guest.service`, then build and sign a new image.
Verify the workload account is non-root and its home/workspace is private.

The RPC supervisor still needs in-guest root for bootstrap networking,
filesystem growth and dropping child credentials. `--workload-user` makes command
children use the workload UID/GID. The restricted unit adds `NoNewPrivileges`,
read-only system paths, protected home directories, private temporary storage
and controlled workspace/resolver writes. These settings are **candidates pending
KVM qualification**, especially live ext4 growth under the service's mount
namespace. They are never silently applied to existing installations.

Before promoting that profile, verify command UID/GID, denial of writes outside
the allowed paths, denial of setuid privilege gain, bootstrap token access,
file upload ownership, DNS, allowed/denied networking, filesystem growth,
checkpoint/backup restore, restart and shutdown. Bind the result to the newly
signed guest hash and host kernel; unit syntax validation is insufficient.

For the host supervisor, root and namespace/chroot, cgroup, identity and network
capabilities are functional requirements. The shipped service retains its
qualified policy. The optional `host-capability-audit.conf` logs relevant syscall
groups on a disposable qualification host. Run every lifecycle, networking,
resize and recovery case and retain the journal before selecting a bounding set.
`host-bounded.candidate.conf` supplies a starting capability/device policy; it is
**unqualified and is not installed as an active drop-in**. Promote only a set
supported by those measurements. Keep rollback instructions and repeat the full
host profile qualification after changing it. Do not claim host hardening from
the presence of an example file.

For the restricted profile, make `/etc/resolv.conf` an existing regular file in
the image before systemd starts the service; the unit explicitly permits writes
to that path for bootstrap DNS. A dangling systemd-resolved symlink is not a
working resolver when systemd-resolved is disabled. Record `readlink`, ownership
and mode in the image build inventory. Validate actual name resolution from the
workload identity after bootstrap and after restart; `curl` against an IP literal
is not a DNS test. Keep allowed/denied IP fixtures as a separate network check.
