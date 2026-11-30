# Dev.4 real KVM retest — 2026-11-29 UTC

**Overall result: FAILED.** Dev.4 fixed the previously observed guest startup resize blocker, but persistent start and recovery after VMM termination failed.

Harness: `fix/kvm-qualification-dev4` at `aad501395ac325a0c18cd0871a0b2af14d6b5d4d`. Installed Debian package: `0.1.0~dev.4`. Signed guest bundle: `agent-runtime-qualification-noble-20261124-dev.4.tar.zst`. Runtime API reported `0.1.0-dev.4`. Release and payload checksums passed, and content integrity and publisher authentication passed before and after the run. The installed signed rootfs is unchanged.

Command: `make verify-infrastructure`, with `RUNTIME_VERIFY_KVM=1`, CLI `/usr/bin/agent-runtime`, storage `/var/lib/agent-runtime`, socket `/run/agent-runtime/host.sock`, jail root `/var/lib/agent-runtime/jails`, and `RUNTIME_VERIFY_ARGS='--iterations 2 --parallel 2 --memory 512 --resize-to 3'`. PATH starts with `/var/lib/agent-runtime/qualification/noble-20261124-dev.4`. Fresh primary and secondary tenant credentials were supplied without logging their values. The run started at 05:24:13 UTC and took 41.630 seconds. Make exited 2; the inner verification runner exited 1 for measured failures. This is not an exit solely due to missing network coverage.

| Case | Result | Evidence |
|---|---|---|
| Hardware preflight | PASSED | KVM opened read/write; API 12; required capabilities present |
| Initial real guest create and authenticated readiness | PASSED, 2/2 | Create took 9.546 and 9.637 seconds; subsequent state polling is not boot latency |
| Idempotent create and tenant boundary | PASSED, 2/2 | Replay kept the machine ID; second tenant received 404 |
| Guest command execution, upload and download | PASSED, 2/2 | Actual authenticated guest operations |
| Live root disk and ext4 growth, 2 to 3 GiB | PASSED, 2/2 | Harness checked allocation, guest block capacity, and increased df filesystem bytes |
| Stop and checkpoint creation | PASSED, 2/2 | Does not establish checkpoint restore correctness |
| Persistent start | FAILED, 2/2 | HTTP 409 LIFECYCLE_FAILED; supervisor: VMM exited before API readiness |
| Full lifecycle iterations | FAILED, 0/2 complete | Both stopped at persistent_start |
| Cgroup resource enforcement and VMM identity | PASSED | cpu.max=100000 100000; memory.max=402653184; pids.max=128; seccomp filter active |
| Owned VMM termination and disk recovery | FAILED | Guest was created, marker uploaded, owned VMM signaled through pidfd, FAILED state observed; subsequent start returned HTTP 409 LIFECYCLE_FAILED |
| Destroy and resource cleanup | PASSED | All four test machines DESTROYED; no Firecracker/Jailer process, receipt, per-machine jail, test cgroup or private socket remains |
| Guest network enforcement | NOT_RUN | Nonrouted run, as requested |
| Checkpoint restore, later restart, encrypted backup/restore | NOT_RUN | Lifecycle stopped at persistent_start; backups were not requested |
| Separate supervisor restart, routed fixtures, multiple-node placement and fencing | NOT_RUN | Outside this initial nonrouted retest |

The immediate failure is a VMM exit before its API socket becomes ready on a subsequent start. The underlying Jailer/Firecracker exit reason is not established by this run: production launch discards stdout and stderr. No source, kernel, signed image or harness modifications were made to bypass the failure. The historical dev.3 result remains FAILED.

All four disposable guests were destroyed by the harness. API and host services were stopped after evidence collection, matching their initial stopped state. Dev.4 remains installed and configured; dev.3 signed artifacts and the original checkout remain available. Prior host/API configurations and fresh test credentials are retained in root-only `/root/dev4-retest`; secrets are excluded from this report and evidence. Networking was not configured for this run.

Evidence: `evidence/nonrouted/report.json`, `evidence/nonrouted/qualified-runtime.json`, helper logs, service journals, command/environment metadata, provenance, artifact hashes, final machine records, cleanup observations, and `evidence/SHA256SUMS`.
