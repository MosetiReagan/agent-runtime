# Initial environment audit

Observed: 2026-11-27T10:11:57.946470+00:00

## Repository audit

The repository initially contained only .git: main, no commits, existing source,
dependencies, tests, remote deployment configuration or useful code to preserve.
The first two attempts made no project changes because their inspection guards
stopped early; the corrected discovery explicitly excludes .git.

## Actual host observations

### repository

Command: `git status --short --branch`

Exit: 0

```text
## No commits yet on main
```

### os

Command: `uname -a`

Exit: 0

```text
Linux build2 6.18.0+ #1 SMP PREEMPT_DYNAMIC Fri Oct 16 14:27:07 UTC 2026 x86_64 x86_64 x86_64 GNU/Linux
```

### distribution

Command: `cat /etc/os-release`

Exit: 0

```text
PRETTY_NAME="Ubuntu 24.04.5 LTS"
NAME="Ubuntu"
VERSION_ID="24.04"
VERSION="24.04.5 LTS (Noble Numbat)"
VERSION_CODENAME=noble
ID=ubuntu
ID_LIKE=debian
HOME_URL="https://www.ubuntu.com/"
SUPPORT_URL="https://help.ubuntu.com/"
BUG_REPORT_URL="https://bugs.launchpad.net/ubuntu/"
PRIVACY_POLICY_URL="https://www.ubuntu.com/legal/terms-and-policies/privacy-policy"
UBUNTU_CODENAME=noble
LOGO=ubuntu-logo
```

### virtualization

Command: `systemd-detect-virt`

Exit: 0

```text
docker
```

### cpu

Command: `lscpu`

Exit: 0

```text
Architecture:                            x86_64
CPU op-mode(s):                          32-bit, 64-bit
Address sizes:                           52 bits physical, 57 bits virtual
Byte Order:                              Little Endian
CPU(s):                                  4
On-line CPU(s) list:                     0-3
Vendor ID:                               AuthenticAMD
Model name:                              AMD EPYC
CPU family:                              25
Model:                                   17
Thread(s) per core:                      1
Core(s) per socket:                      4
Socket(s):                               1
Stepping:                                1
BogoMIPS:                                6499.99
Flags:                                   fpu vme de pse tsc msr pae mce cx8 apic sep mtrr pge mca cmov pat pse36 clflush mmx fxsr sse sse2 ht syscall nx mmxext fxsr_opt pdpe1gb rdtscp lm constant_tsc rep_good nopl xtopology nonstop_tsc cpuid extd_apicid tsc_known_freq pni pclmulqdq ssse3 fma cx16 pcid sse4_1 sse4_2 x2apic movbe popcnt tsc_deadline_timer aes xsave avx f16c rdrand hypervisor lahf_lm cmp_legacy svm cr8_legacy abm sse4a misalignsse 3dnowprefetch osvw topoext perfctr_core ssbd perfmon_v2 ibrs ibpb stibp ibrs_enhanced vmmcall fsgsbase tsc_adjust bmi1 avx2 smep bmi2 erms invpcid avx512f avx512dq rdseed adx smap avx512ifma clflushopt clwb avx512cd sha_ni avx512bw avx512vl xsaveopt xsavec xgetbv1 xsaves avx512_bf16 clzero xsaveerptr wbnoinvd arat npt lbrv nrip_save tsc_scale vmcb_clean flushbyasid pausefilter pfthreshold v_vmsave_vmload vgif vnmi avx512vbmi umip pku ospke avx512_vbmi2 gfni vaes vpclmulqdq avx512_vnni avx512_bitalg avx512_vpopcntdq rdpid fsrm flush_l1d
Virtualization:                          AMD-V
Hypervisor vendor:                       KVM
Virtualization type:                     full
L1d cache:                               128 KiB (4 instances)
L1i cache:                               128 KiB (4 instances)
L2 cache:                                4 MiB (4 instances)
L3 cache:                                32 MiB (1 instance)
NUMA node(s):                            1
NUMA node0 CPU(s):                       0-3
Vulnerability Gather data sampling:      Not affected
Vulnerability Ghostwrite:                Not affected
Vulnerability Indirect target selection: Not affected
Vulnerability Itlb multihit:             Not affected
Vulnerability L1tf:                      Not affected
Vulnerability Mds:                       Not affected
Vulnerability Meltdown:                  Not affected
Vulnerability Mmio stale data:           Not affected
Vulnerability Old microcode:             Not affected
Vulnerability Reg file data sampling:    Not affected
Vulnerability Retbleed:                  Not affected
Vulnerability Spec rstack overflow:      Mitigation; Safe RET
Vulnerability Spec store bypass:         Mitigation; Speculative Store Bypass disabled via prctl
Vulnerability Spectre v1:                Mitigation; usercopy/swapgs barriers and __user pointer sanitization
Vulnerability Spectre v2:                Mitigation; Enhanced / Automatic IBRS; IBPB conditional; STIBP disabled; PBRSB-eIBRS Not affected; BHI Not affected
Vulnerability Srbds:                     Not affected
Vulnerability Tsa:                       Not affected
Vulnerability Tsx async abort:           Not affected
Vulnerability Vmscape:                   Not affected
```

### kernel_modules

Command: `sh -c ls -d /sys/module/kvm* 2>/dev/null; cat /sys/module/kvm_intel/parameters/nested /sys/module/kvm_amd/parameters/nested 2>/dev/null`

Exit: 0

```text
/sys/module/kvm
/sys/module/kvm_amd
/sys/module/kvm_intel
Y
1
```

### cgroup

Command: `sh -c stat -fc %T /sys/fs/cgroup; cat /sys/fs/cgroup/cgroup.controllers /sys/fs/cgroup/cgroup.subtree_control /proc/self/cgroup`

Exit: 0

```text
cgroup2fs
cpuset cpu io memory hugetlb pids
cpuset cpu io memory hugetlb pids
0::/
```

### filesystem

Command: `findmnt -T /home/boxd/f -o TARGET,SOURCE,FSTYPE,OPTIONS`

Exit: 0

```text
TARGET SOURCE   FSTYPE OPTIONS
/      /dev/vda ext4   rw,relatime
```

### resources

Command: `sh -c nproc; free -b; df -B1 /home/boxd/f; cat /sys/fs/cgroup/cpu.max /sys/fs/cgroup/memory.max 2>/dev/null`

Exit: 1

```text
4
               total        used        free      shared  buff/cache   available
Mem:     16793759744  1075638272 12442419200    46575616  3630596096 15718121472
Swap:     1073737728           0  1073737728
Filesystem        1B-blocks       Used   Available Use% Mounted on
/dev/vda       105089261568 9105993728 90597781504  10% /
```

### identity_capabilities

Command: `sh -c id; command -v capsh >/dev/null && capsh --print; sed -n "/^Cap/p" /proc/self/status`

Exit: 0

```text
uid=1000(boxd) gid=1000(boxd) groups=1000(boxd),4(adm),20(dialout),24(cdrom),25(floppy),27(sudo),29(audio),30(dip),44(video),46(plugdev),108(docker)
Current: =
Bounding set =cap_chown,cap_dac_override,cap_dac_read_search,cap_fowner,cap_fsetid,cap_kill,cap_setgid,cap_setuid,cap_setpcap,cap_linux_immutable,cap_net_bind_service,cap_net_broadcast,cap_net_admin,cap_net_raw,cap_ipc_lock,cap_ipc_owner,cap_sys_module,cap_sys_rawio,cap_sys_chroot,cap_sys_ptrace,cap_sys_pacct,cap_sys_admin,cap_sys_boot,cap_sys_nice,cap_sys_resource,cap_sys_time,cap_sys_tty_config,cap_mknod,cap_lease,cap_audit_write,cap_audit_control,cap_setfcap,cap_mac_override,cap_mac_admin,cap_syslog,cap_wake_alarm,cap_block_suspend,cap_audit_read,cap_perfmon,cap_bpf,cap_checkpoint_restore
Ambient set =
Current IAB:
Securebits: 00/0x0/1'b0 (no-new-privs=0)
 secure-noroot: no (unlocked)
 secure-no-suid-fixup: no (unlocked)
 secure-keep-caps: no (unlocked)
 secure-no-ambient-raise: no (unlocked)
uid=1000(boxd) euid=1000(boxd)
gid=1000(boxd)
groups=4(adm),20(dialout),24(cdrom),25(floppy),27(sudo),29(audio),30(dip),44(video),46(plugdev),108(docker),1000(boxd)
Guessed mode: HYBRID (4)
CapInh:	0000000000000000
CapPrm:	0000000000000000
CapEff:	0000000000000000
CapBnd:	000001ffffffffff
CapAmb:	0000000000000000
```

### devices

Command: `ls -l /dev/kvm /dev/net/tun`

Exit: 0

```text
crw-rw---- 1 root kvm  10, 232 Nov  3 23:40 /dev/kvm
crw-rw-rw- 1 root root 10, 200 Nov  3 23:40 /dev/net/tun
```

### network

Command: `sh -c ip -j link show; ip -j route show`

Exit: 0

```text
[{"ifindex":1,"ifname":"lo","flags":["LOOPBACK","UP","LOWER_UP"],"mtu":65536,"qdisc":"noqueue","operstate":"UNKNOWN","linkmode":"DEFAULT","group":"default","txqlen":1000,"link_type":"loopback","address":"00:00:00:00:00:00","broadcast":"00:00:00:00:00:00"},{"ifindex":2,"ifname":"eth0","flags":["BROADCAST","MULTICAST","UP","LOWER_UP"],"mtu":1500,"qdisc":"pfifo_fast","operstate":"UP","linkmode":"DEFAULT","group":"default","txqlen":1000,"link_type":"ether","address":"02:00:0a:7a:e9:96","broadcast":"ff:ff:ff:ff:ff:ff","permaddr":"02:00:0a:7a:a6:c2"},{"ifindex":3,"ifname":"docker0","flags":["BROADCAST","MULTICAST","UP","LOWER_UP"],"mtu":1500,"qdisc":"noqueue","operstate":"UP","linkmode":"DEFAULT","group":"default","link_type":"ether","address":"fa:3a:71:0c:e3:2f","broadcast":"ff:ff:ff:ff:ff:ff"},{"ifindex":4,"link_index":2,"ifname":"veth2c0327d","flags":["BROADCAST","MULTICAST","UP","LOWER_UP"],"mtu":1500,"qdisc":"noqueue","master":"docker0","operstate":"UP","linkmode":"DEFAULT","group":"default","link_type":"ether","address":"2a:ba:77:3b:1b:2c","broadcast":"ff:ff:ff:ff:ff:ff","link_netnsid":0},{"ifindex":5,"link_index":2,"ifname":"veth5d1cde7","flags":["BROADCAST","MULTICAST","UP","LOWER_UP"],"mtu":1500,"qdisc":"noqueue","master":"docker0","operstate":"UP","linkmode":"DEFAULT","group":"default","link_type":"ether","address":"42:ea:0a:60:80:11","broadcast":"ff:ff:ff:ff:ff:ff","link_netnsid":1}]
[{"dst":"default","gateway":"10.122.0.1","dev":"eth0","flags":[]},{"dst":"10.122.0.0/16","dev":"eth0","protocol":"kernel","scope":"link","prefsrc":"10.122.233.150","flags":[]},{"dst":"172.17.0.0/16","dev":"docker0","protocol":"kernel","scope":"link","prefsrc":"172.17.0.1","flags":[]}]
```

### network_namespace_probe

Command: `unshare --net true`

Exit: 1

```text
unshare: unshare failed: Operation not permitted
```

### go

Command: `go version`

Exit: 0

```text
go version go1.22.2 linux/amd64
```

### packages

Command: `sh -c for x in firecracker jailer ip nft unshare mkfs.ext4 e2fsck cp findmnt git python3; do command -v "$x" || true; done`

Exit: 0

```text
/usr/sbin/ip
/usr/sbin/nft
/usr/bin/unshare
/usr/sbin/mkfs.ext4
/usr/sbin/e2fsck
/usr/bin/cp
/usr/bin/findmnt
/usr/bin/git
/usr/bin/python3
```

## Compatibility, verified support and blockers

Actual doctor classification: **UNSUPPORTED**.

- kvm_device: FAIL — open /dev/kvm: permission denied
- cgroup_delegation: WARN — read-only inspection cannot establish delegated limit enforcement; subtree=cpuset cpu io memory hugetlb pids
- filesystem: WARN — ext4   rw,relatime; reflink/quotas require isolated scratch validation
- cap_net_admin: FAIL — TAP/nftables
- cap_sys_admin: FAIL — namespace isolation
- cap_sys_chroot: FAIL — Jailer chroot
- cap_setuid: FAIL — drop VMM identity
- cap_setgid: FAIL — drop VMM group
- cap_mknod: FAIL — Jailer device setup
- provisioning_identity: FAIL — not root; current Jailer provisioning profile cannot run under this identity
- firecracker: FAIL — not found in operator-controlled PATH
- jailer: FAIL — not found in operator-controlled PATH
- artifact_provenance: WARN — supported matching VMM/Jailer releases and image signatures not established by binary presence
- host_environment: WARN — docker; actual guest boot still required
- nested_virtualization: WARN — intel nested=Y; amd nested=1; module values do not prove nested guest boot

KVM presence/access/ioctl results, not CPU model or vmx/svm flags, determine the
KVM preflight result. No Linux guest boot or nested virtualization execution was
verified. A VM descriptor success alone would not prove guest execution.
The host is not a qualified runtime deployment target.

## Resource limitations

CPU affinity, kernel-visible RAM/free disk and root cgroup ceilings are recorded
above at a point in time. Nested cgroup ancestor ceilings are not automatically
resolved by this first doctor implementation. No concurrency/capacity or minimum
safe headroom has been measured. Reflink feasibility is separately tested on this
repository filesystem; it never establishes VM persistence or quota enforcement.

## Recommended development/deployment environment

Use an individually qualified Linux x86-64 dedicated host, or a provider-supported
VPS with actual accessible KVM, delegated cgroup v2 cpu/memory/pids, tun/TAP,
network administration and Jailer privileges. Qualify each existing Deployxa server
separately; no Deployxa server credentials/inventory were supplied or inspected.
Containerized supporting services do not qualify container isolation as VM isolation.
No automatic provider-restriction bypass is attempted. No production network,
firewall, service, host device permissions or kernel modules were changed.

## Evidence and next engineering actions

See ../evidence/initial-host.json, ../evidence/doctor.json, ../evidence/checks.json
and ../evidence/firecracker-preflight.json. Resolve actual failed host requirements
on an approved machine; stage supported matching pinned Firecracker/Jailer and
trusted signed images; follow deployment/HARDWARE_REQUIREMENTS.md for a jailed
boot/vsock proof. Network tests require a real guest and operator-approved host
network configuration. M0 remains incomplete; do not skip to M1.
