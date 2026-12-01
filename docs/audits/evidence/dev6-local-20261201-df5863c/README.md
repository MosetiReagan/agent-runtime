# Runstead dev.6 follow-up qualification — December 1, 2026

This run qualifies the exact host-agent artifact built from clean source commit
`df5863c6a3d880648a505f3c2c150e0135b06403` with Go 1.27.4. Its SHA-256 is
`6ca52dff186b04a80439605d149d247d49b1d971d846b7a1e36a087b4b02ad21`.
[subject.json](subject.json) also identifies the reused signed dev.4 guest,
kernel, Firecracker and Jailer. This is fresh evidence for the installation and
capacity follow-up artifact; it does not qualify later rebuilds.

## Executed results

- All 41 lifecycle measurements passed with two concurrent guests: authenticated
  boot/execution, tenant isolation, file transfer, persistent restart, live disk
  growth, checkpoints, encrypted backup/restore, and destruction.
- Live resource-enforcement and owned-process recovery probes passed. Assembly
  and strict evaluation returned `QUALIFIED` for the exact `local` subject.
  Pairing the same evidence with the earlier `1d00750` source correctly failed.
- The packaged host unit, adapted only for isolated executable, configuration,
  state and runtime paths plus the signed-tool PATH, passed its `ExecStartPre`
  doctor gate and ran the guests. With an intentionally excessive 20 GiB disk
  budget, systemd startup failed at preflight with `MainPID=0`. The test unit was
  stopped immediately to prevent automatic retries.
- Archive, Debian and RPM verification passed from committed source `df5863c`.
  These checks build packages and test archive signing/reproducibility with
  temporary test keys; they do not establish independent package installation,
  reboot acceptance, or production signing ownership.
- The two-iteration benchmark at concurrency two passed with a 1 MiB logical
  transfer payload and backup/restore. Packaging checks ran concurrently on the
  same two-vCPU host. These observations are smoke evidence, not uncontended
  latency, statistical performance, density, mixed-route or backlog acceptance.
- All six machines from the successful run were `DESTROYED`; no live jail or
  process receipt remained, and the test supervisor was inactive.

## Fixture corrections and scope

The initial isolated fixture failed: its directory produced an overlong Unix
socket pathname, and its aggregate 3 GiB disk budget could not admit two 2 GiB
guests. The allocated failed machine was destroyed before retrying. The failed
measurements are retained in [fixture-attempt1-runtime.json](fixture-attempt1-runtime.json).
The corrected fixture used `/var/lib/rs6-df5863c` and a 6 GiB aggregate disk
budget. Doctor rejected the original 20 GiB budget because only about 7 GiB was
free; it accepted the bounded 6 GiB test budget. The preflight was not bypassed.

This run used disabled guest networking and a same-host private backup replica.
It adds no routed, hosted, cross-zone, hardened-profile, independent-operator,
or production-performance qualification. The adapted service was a temporary
test fixture; production services were not installed or enabled. The earlier
qualification and independent review remain tied to their own exact revisions.

## Retained evidence

[commands.json](commands.json) records exit codes and elapsed times;
[local-profile.json](local-profile.json) and [verdict.json](verdict.json) record
the assembled gates and strict verdict. Doctor reports, the adapted unit,
service journal, systemd rejection, raw lifecycle/resource/recovery/benchmark
measurements, the packaging report and command logs, and cleanup are retained
alongside them. [test-setup.json](test-setup.json) records fixture constraints.
`SHA256SUMS` covers every retained file except the checksum manifest itself.

Independent guided installation, concurrent mixed-route and backlog-drain
measurements with approved thresholds, scale-tiered guest performance, production
signing ownership, and qualification of other intended profiles remain open.
