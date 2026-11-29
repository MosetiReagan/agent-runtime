# KVM corrective qualification — 2026-11-29

**Nonrouted qualification: PASSED. Routed qualification: PASSED. Two-node
fenced recovery: BLOCKED_INFRASTRUCTURE.** These are observations on the
dedicated KVM host, not production release approval.

The work started at dev.4 qualification commit
`aad501395ac325a0c18cd0871a0b2af14d6b5d4d`, on branch
`qualification/kvm-dev5-recovery`. The final installed host package was built
from clean fix commit `a6da73c3e2003dd292d44f95cb508ab41750d18c`.
The signed dev.4 guest, kernel, and pinned Firecracker/Jailer 1.18.0 pair were
reused unchanged. No guest rebuild or new signing key was needed.

The prior dev.4 result remains **FAILED**. Its two initial guests passed
readiness, execution, transfer, tenant isolation, growth, stop and checkpoint
creation, but persistent starts and VMM termination recovery failed. That
[original report and structured evidence](evidence/kvm-dev5-20261129/dev4-baseline/RESULTS.md)
are preserved alongside every intervening failed run.

## Confirmed causes and fixes

1. **Stale Jailer PID file.** Both a plain stop → start and a separate
   stop → checkpoint → start failed before the Firecracker API socket became
   ready. Checkpoint creation was not necessary. The existing journal lacked
   child output. Diagnostic package `0.1.0~dev.5.diagnostics` captured Jailer
   exit status **1** and the exact cause:

   ```text
   Failed to open file /firecracker.pid: File exists (os error 17)
   ```

   First and second launches used the same owned jail, UID/GID and persistent
   disk. Stop had removed the sockets and cgroup, but retained the root-owned
   `0600` `firecracker.pid`. Jailer creates that file exclusively. Fix
   `4d5ea37ee269e027761cad3199f800e97cc4dfb1` removes the recorded executable's
   `.pid` file only after the receipt-verified VMM has exited. PID-file contents
   never authorize a signal. The regression reproduces exclusive creation
   failure with the old cleanup and verifies repeated launches with ordinary
   and versioned executable names while preserving the kernel and root disk.

2. **Cgroup exit-accounting race.** The next complete lifecycle run passed
   2/2 iterations, but a resource helper's destroy failed. Added host cleanup
   diagnostics reproduced `managed cgroup still has processes`. The process
   leader was already unavailable, while the kernel still reported
   `populated 1` briefly; reconciliation subsequently finished cleanup. Fix
   `568722194be0ef1e19b46b4dda1fa4d54695aed7` waits up to two seconds, within
   the caller's deadline, for `populated 0` before removing the cgroup. It
   signals no extra task and fails closed on timeout. Tests cover delayed
   drain and refusal at the deadline. Six consecutive focused resource and
   cleanup cases then passed, followed by the full suites.

3. **Published-ingress conntrack leak.** Routed allow/deny, backup restore,
   and the full suite passed. A separate published-port case then observed an
   allowed client's NAT entry remaining immediately after destroy. Its
   original source was the client; its reply source was the guest. Cleanup
   selected only the guest as original source. Fix
   `a6da73c3e2003dd292d44f95cb508ab41750d18c` evicts both original-source and
   reply-source entries for the recorded guest IP before releasing its lease.
   It never selects a shared public address or the external client. A stateful
   regression fails under the old selection, preserves another guest's flow,
   and checks that an eviction error is not ignored. The installed fix passed
   the focused ingress case with zero remaining guest flows, then both full
   suites again.

Diagnostic commits `c5aa6f4` and `fff49a2` retain a bounded 16 KiB startup tail
in host memory, stage, machine ID, child exit status and signal. Capture is
disabled and cleared after authenticated readiness. Startup failure is logged
before rollback; credentials are redacted, and tenant errors remain generic.
The durable process-receipt gate and pidfd identity checks remain intact.
[Failure logs, launch comparison, and regression evidence](evidence/kvm-dev5-20261129/README.md)

## Verification and installed artifacts

`make verify` exited **0** from the clean final fix commit using Go 1.27.4.
All **16 software checks PASSED**, including race tests, PostgreSQL integration,
dependency scans, reproducible archive/signature checks and Debian/RPM
packaging. Its four infrastructure placeholders were
`BLOCKED_INFRASTRUCTURE` for the unprivileged build account; the separate root
KVM runs below observed the live gates.
[Software report](evidence/kvm-dev5-20261129/software/report.json)

The versioned Debian package was built after that verification and installed.
`dpkg-query` reported `0.1.0~dev.5.2`, the CLI and runtime API reported
`0.1.0-dev.5.2`, and `dpkg -V agent-runtime` passed.
[Package and installed-binary provenance](evidence/kvm-dev5-20261129/package-provenance.json)

```text
a13bbbc00622c73e1abe0cc085ed9446120382127b798504026b5fd00a1a80e6  agent-runtime_0.1.0~dev.5.2_amd64.deb
11f42e2f947512ea9a26b252036bfaa55d0ef6c115dbedffe369bddfe1deeaf9  agent-runtime-qualification-noble-20261124-dev.4.tar.zst
00f2a4033fe0a519b63fd68346f9ffaa40149c439a64f15a25ffcb3b84bf29bd  rootfs.ext4
bd8327904d74bb95d02ba2e5ad4a3f4e791a58ec64fb377615e87f645cf82afa  kernel
b33f46cd6d88834cf6a4f8d184f08f219809c636236bffd286d233a60602a2ba  firecracker
ddadbaa15b5c942271a83b7040ca7259c8ccf92a9e08d44cce0b86fa407ba460  jailer
58c56db0cbb49999affebc9d69ad6b89d8048ce88d73d759a04c1456cac0c013  publisher SPKI SHA-256
```

The installed signed manifest and payloads verified after testing; the rootfs
hash still matches the original dev.4 input.
[Guest hashes](evidence/kvm-dev5-20261129/guest-provenance.json) ·
[Final signature/integrity verification](evidence/kvm-dev5-20261129/signed-guest-after.json)

## Final observed gates

Both full runs used `make verify-infrastructure`, installed CLI
`/usr/bin/agent-runtime`, storage `/var/lib/agent-runtime`, socket
`/run/agent-runtime/host.sock`, jail root `/var/lib/agent-runtime/jails`, primary
and separate tenant credentials, and the pinned dev.4 directory first in PATH.
The workload arguments were exactly
`--iterations 2 --parallel 2 --memory 512 --resize-to 3`.
The routed run additionally used the approved test fixture JSON and `--backups`.
The unchanged identity-checking recovery helper uses its existing 256 MiB
allocation; the two main iterations use the requested 512 MiB each.

| Gate | Status | Actual observation |
|---|---|---|
| Clean-checkout software verification | PASSED | 16 software checks; exit 0 |
| Hardware/KVM preflight | PASSED | Both final root runs |
| Create and authenticated readiness | PASSED | 2/2 in each final suite |
| Idempotency, command execution, upload/download, tenant isolation | PASSED | 2/2 in each final suite |
| Live disk and ext4 growth, 2 → 3 GiB | PASSED | Allocation, block capacity and increased filesystem size checked, 2/2 |
| Plain stop/start without checkpoint | PASSED | Focused persistent guest and marker; same lifecycle code in final package |
| Persistent start and marker data | PASSED | 2/2 in each final suite |
| Filesystem checkpoint creation, restore and marker data | PASSED | Focused case and 2/2 in each final suite |
| Restart and marker data | PASSED | 2/2 in each final suite |
| Cgroup limits, assigned identity and seccomp | PASSED | Existing host helper passed both final suites; six focused cleanup runs passed |
| Owned VMM termination and disk recovery | PASSED | Existing helper verified identity, signaled through pidfd, observed FAILED, started and read marker |
| Nonrouted network coverage | NOT_RUN | Expected; no guest network configured for this pass |
| Routed egress allow/deny | PASSED | 2/2; both test listeners first answered from both independent clients |
| Encrypted backup and restore marker | PASSED | 2/2 in the final routed suite |
| Published ingress allow/deny and immediate flow cleanup | PASSED | Allowed source read marker, blocked source failed; no guest flow after destroy on dev.5.2 |
| Encrypted replica integrity, tamper rejection and replica restore | PASSED | Primary/replica hashes matched; corruption returned RESTORE_FAILED without replacing disk; missing primary restored marker from replica |
| Supervisor service restart and explicit disk recovery | PASSED | Same machine ID and marker recovered by explicit start after systemd killed its VMM; not a claim of automatic VMM relaunch |
| Destroy and complete test-resource cleanup | PASSED | All primary-tenant records DESTROYED; node metrics show zero reserved CPU, memory and disk |
| Two-node placement, external fencing and off-host recovery | BLOCKED_INFRASTRUCTURE | Only local node configured; no approved second node, enrollment, fencing fixture or off-host replica storage supplied |

The final nonrouted run began **06:15:24 UTC**, took **77.304 seconds**, and
make exited **2 solely for the expected NOT_RUN network gate**. Its lifecycle,
resource and termination gates all passed. The final routed run began
**06:16:51 UTC**, took **97.034 seconds**, and make exited **0**. Both
`report.json` and `qualified-runtime.json` were read, including after nonzero
make exits.
[Nonrouted report](evidence/kvm-dev5-20261129/nonrouted/report.json) ·
[Nonrouted measurements](evidence/kvm-dev5-20261129/nonrouted/qualified-runtime.json) ·
[Routed report](evidence/kvm-dev5-20261129/routed/report.json) ·
[Routed measurements](evidence/kvm-dev5-20261129/routed/qualified-runtime.json)

The extra replica/tamper and service-restart cases completed on dev.5.1;
their storage and lifecycle code is unchanged in dev.5.2. The final dev.5.2
routed suite repeated encrypted backup/restore, and its separate ingress case
repeated the affected network cleanup. A fixture-import mistake and a
collector's failure to retry the API socket creation window are retained as
harness attempts, rather than mislabeled infrastructure blockers.

## Cleanup and retained evidence

At **06:19:33 UTC**, 49 primary-tenant machine records were DESTROYED.
Supervisor metrics counted 58 DESTROYED records across the node, no records in
any active state, and zero reserved vCPU, memory and disk. No test VMM/Jailer,
receipt, private guest socket, per-machine jail, cgroup, network lease,
namespace, TAP/veth, managed route or nftables table remained. The focused
ingress check also verified conntrack removal immediately after destroy.
Test backup archives were removed only after recording their hashes.

The API, supervisor and fixture listener are stopped. The protected nonrouted
host configuration and IPv4 forwarding value `0` were restored. Dev.5.2 and
the original signed guest inputs remain installed. The final credential scan
found neither API credential nor the protected backup key in retained evidence.
[Cleanup](evidence/kvm-dev5-20261129/final-cleanup.json) ·
[Allocation metrics](evidence/kvm-dev5-20261129/final-metrics.txt) ·
[Credential scan](evidence/kvm-dev5-20261129/credential-scan.json)

Full local evidence remains in `/home/ubuntu/kvm-dev5/evidence`, including the
host journals, earlier failures and raw launch/mount observations. The original
`.artifacts/verification/` directories remain under
`/home/ubuntu/agent-runtime-dev4`; the final software, nonrouted and routed
directories are `all-96k1pfgx`, `infrastructure-aeik7ce4` and
`infrastructure-m33_iku2`. The installed Debian package remains under
`.artifacts/packages/`. The original `/home/ubuntu/dev4-retest` results were
not overwritten. Root-only credentials/configuration backups remain outside
the repository. The committed redacted evidence has its own checksum index
and mapping to original local file hashes.
[Evidence index](evidence/kvm-dev5-20261129/README.md) ·
[Checksums](evidence/kvm-dev5-20261129/SHA256SUMS)
