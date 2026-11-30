# Dev.6 local-profile evidence — November 30, 2026

The exact **running host-agent artifact** qualified here was built from
`6c459ee4173b4ba0b825c71efcbb5fa9e3a1456a`, version `0.1.0-dev.6`, using Go 1.27.4.
Its SHA-256 is recorded in `subject.json`. The signed, pristine dev.4 guest,
kernel and Firecracker/Jailer inputs are identified by their own exact digests.
This is a new host-runtime measurement with those historical guest inputs, not a
new restricted guest or a blanket qualification of future rebuilds.

The dedicated host ran a separate transient supervisor, metadata/jail roots,
test credentials and backup locations. Networking was disabled. No AWS resource
was provisioned. Backup replication in this run used a separate **same-host test
directory**, so it does not establish off-host availability or disaster recovery.

## Results

- `software-verification.json`: complete clean software verification on `6c459ee`
  passed, including race/vet/build, clients, PostgreSQL/restore, fuzz/security,
  signing/reproducibility and Debian/RPM packaging. The unprivileged process
  correctly retained four infrastructure checks outside its software scope.
- `qualified-runtime.json`: two concurrent real-guest iterations passed lifecycle,
  execution, tenant isolation, persistent data, live block/filesystem growth,
  checkpoints, encrypted backup restore, restart and destruction.
- `resources.json` and `recovery.json`: live jail UID/GID, seccomp filter, assigned
  root **device/inode**, kernel cgroup limits, owned-VMM termination/recovery and
  marker persistence passed. Destroy removed each owned jail, receipt and cgroup.
- `local-profile.json` and `verdict.json`: the profile assembler and exact-subject
  evaluator returned `QUALIFIED` for the local profile.
- `mismatched-current-source-gate.log`: the same evidence was deliberately paired
  with a different source revision and rejected. A later source checkout or newly
  rebuilt binary cannot inherit this result.
- `runtime-benchmark.json`: two actual iterations at concurrency two passed, with
  a 1 MiB logical transfer payload and warmed host/image cache. Raw measurements
  include provisioning, first command, transfer, checkpoint, encrypted backup,
  restores, persistent start and cleanup. Peak observed live workspaces was two.
  **This is a benchmark smoke run, not statistical performance/density qualification.**
- `final-cleanup.json`: all eight test machines, including diagnostic/failed-probe
  guests, were DESTROYED; no active machine, receipt or owned jail remained. The
  transient supervisor was subsequently stopped.

## Probe correction and retained failure

The first service-start probe ran before its Unix socket was ready and created
no guest. That orchestration failure remains in the private execution log.
The completed two-guest lifecycle run was not repeated or rewritten.

The first resource probe compared the text returned through `/proc/PID/root`
with the host jail path and failed. `chroot-diagnostic.json` established that the
kernel link rendered `/` in the process mount namespace while its device/inode
was exactly the assigned jail directory. `resources.log` retains the failed
comparison. The corrected probe compares filesystem object identity, checks a
wrong directory fails, and records its script hash. Resource and recovery stages
were resumed using harness commit
`49716c570c44fb1c5cf973cb8bee81e547fceed6` against the unchanged `6c459ee` runtime.
`commands.json` retains both the failed probe and the successful replacement
measurements with their actual exit codes and timings.

The raw profile uses its original absolute collection paths as evidence
references. The corresponding files are copied here byte-for-byte under the same
basenames. Published reports were scanned against the private test credentials
and backup key encodings; no matching secret was copied. Configuration, tokens,
private keys, guest disks and full service/audit logs are not published.

Routed networking/cleanup, hosted multi-node recovery, the restricted guest unit,
host capability bounding, independent review and independent reproduction remain
outside this local-profile result. Apply the strict gate to the exact artifacts
chosen for any release. See [qualification semantics](../../../QUALIFICATION.md).
