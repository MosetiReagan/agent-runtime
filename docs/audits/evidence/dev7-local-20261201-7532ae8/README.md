# Runstead dev.7 local qualification and reference measurements — December 1, 2026

This record identifies clean source commit
`7532ae8a6394458c92b430ed2ee399afa853e52b`, version `0.1.0-dev.7`, built with
Go 1.27.4. The host-agent SHA-256 is
`38944bbf1682b8366579852d71577fb86c8acc8eff0d9a67677648536d0f636a`.
[subject.json](subject.json) identifies the exact runtime and reused signed
dev.4 guest/kernel/Firecracker/Jailer inputs. Later rebuilt binaries require
their own qualification.

## Executed checks

- All **25 software checks** passed: Go build/vet/race, Python and TypeScript,
  SDK/CLI contracts, real PostgreSQL migrations and restore drill, mixed-route
  capacity correctness, six fuzz targets, dependency scans, signed/reproducible
  archive and Debian/RPM packaging, and documentation/OpenAPI checks.
  [Software report](software-passed/report.json). Its four infrastructure cases
  correctly remained blocked for the unprivileged runner; the separate root KVM
  run below supplies the local-profile evidence.
- All **41 lifecycle measurements** passed with two concurrent guests, including
  tenant isolation, execution, file transfer, persistent restart, live disk
  growth, checkpoints, encrypted backup/restore and destruction.
  [Raw lifecycle results](qualified-runtime.json).
- Live cgroup/seccomp/Jailer resource checks and owned-process recovery passed.
  The assembled exact-artifact `local` profile returned **QUALIFIED**.
  [Profile](local-profile.json) · [Verdict](verdict.json).
- The adapted packaged host unit passed its real doctor startup gate. A deliberate
  20 GiB disk budget failed preflight with `MainPID=0`. Applying the successful
  evidence to the earlier `df5863c` source identity failed closed as expected.
  [Startup rejection](systemd-startup-rejection.json) ·
  [Wrong-source rejection](mismatched-source-gate.json).
- A separate two-guest, 1 MiB logical-transfer benchmark with encrypted backup
  and restore passed. [Raw smoke results](runtime-benchmark.json).

## Concurrent HTTP/PostgreSQL and backlog measurements

The [reference workload](control-plane/control-plane.json) used five tenants,
100 concurrent clients, 100 tenant admission slots, four held relay streams,
and an explicitly selected **250 ms warmed p95 local regression budget**. The
configuration differs from conservative shipped defaults. Actual HTTP,
admission and SQL ran against a private PostgreSQL 16.15 cluster; TLS relay,
node results and billing receivers were controlled fixtures. No compute node
or production billing provider was contacted.

| Phase | Samples | p95 latency |
|---|---:|---:|
| Cold pool with saturated relay, retained separately | 1,000 | 228.707 ms |
| Warm mixed routes with saturated relay | 1,000 | 75.961 ms |
| Mixed routes during dispatch backlog drain | 1,000 | 99.962 ms |
| Mixed routes during billing outbox drain | 1,000 | 88.642 ms |

All warmed aggregate and per-tenant budgets passed. The cold phase has no
adopted budget; its tenant-0 p95 was 252.305 ms. All 4,305 recorded requests
(including enqueue/drain requests) and grouped p50/p95/p99 remain in the raw
report. All 100 dispatch jobs drained in 0.731 s; all 100 signed billing events
were delivered in 6.018 s with signature and deduplication checks. Queue depth
and oldest age are retained. Ten full refreshes of 10,000 nodes took
27.816–31.636 ms; 10,001 nodes were rejected. PostgreSQL was stopped and its
temporary cluster removed.

The request-metrics microbenchmark measured 320.2–324.0 ns/op with one CPU and
280.4–283.4 ns/op with two CPUs, with 232 B/op and five allocations/op in every
trial. [Raw metrics benchmark](dev7-metrics-benchmark.txt.gz). These are local
instrumentation observations, not end-to-end network latency measurements.

## Real-guest concurrency tiers

Each tier completed 12 iterations with 8 MiB logical upload/download payloads,
one vCPU, 256 MiB guest memory and a 2 GiB disk per guest. The same host had two
logical CPUs and 8,153,931,776 bytes of memory. Its configured test capacity was
four vCPUs, 4,096 MiB and 8 GiB aggregate disk; concurrency four therefore used
**2:1 declared CPU overcommit**. The image and host caches were warmed after
qualification. No other verification workload was intentionally run alongside
these tiers.

| Concurrency | Iterations | First command p95 | Checkpoint p95 | Persistent start p95 |
|---|---:|---:|---:|---:|
| 1 | 12 | 4.930 s | 3.797 s | 2.311 s |
| 2 | 12 | 9.382 s | 7.277 s | 4.092 s |
| 4 | 12 | 19.890 s | 29.249 s | 7.648 s |

All 36 iterations and 468 operation measurements passed, with no errors or
cleanup failures. Observed peak live workspaces matched each tier. The
[declared budgets](scale-tiers/budgets.json) were written before measurement and
all passed, including the 30 s checkpoint budget at concurrency four.
[Tier verdict](scale-tiers/verdict.json) ·
[Concurrency 1](scale-tiers/concurrency-1.json) ·
[Concurrency 2](scale-tiers/concurrency-2.json) ·
[Concurrency 4](scale-tiers/concurrency-4.json).

Twelve samples per tier provide a local regression reference; the nearest-rank
p95 is the maximum of those twelve values. They do not establish stable tail
latency, maximum density or a production SLO. Transfer rates describe API payload
bytes, not physical block-device throughput. These tiers did not run encrypted
backups; backup/restore was exercised by the separate lifecycle and smoke runs.

## Failed trials and corrections

The earlier `822447a` artifact passed lifecycle, resource/recovery and strict
local qualification, but its smoke benchmark failed because checkpoint deletion
was attempted after starting the guest. Commit `7532ae8` moves deletion to the
stopped phase. The complete failed artifact's reports and logs are retained in
[failed-artifact-822447a](failed-artifact-822447a/822447a17d06-attempt2/runtime-benchmark.json).

The first dev.7 software run overlapped KVM work on the same two-CPU host. Its
cold database-pool acquisition returned HTTP 503/504 and the capacity fixture
failed. [Failed report](software-failed-overlap/report.json) ·
[Raw failed workload](software-failed-overlap/control-plane-capacity.json).
The final software run and explicit reference workload ran separately and passed.
The failed run is retained as an observed overload boundary, not discarded or
relabelled as a passing trial.

## Cleanup and retained scope

All **42 successful-run machines were DESTROYED**; no live jail or process
receipt remained. The temporary supervisor was stopped and its unit removed.
[Final cleanup](final-cleanup.json). Disposable checkpoint/backup/replica payloads
were removed only for the isolated qualification tenant's destroyed machines,
reclaiming 4,152,770,560 allocated bytes; metadata and private keys remain private.
[Payload cleanup receipt](payload-cleanup.json).

The profile had disabled guest networking and a same-host private backup replica.
It adds no routed, hosted, cross-zone, hardened, independent-installation or
production-signing approval. Independent guided install/upgrade/reboot/recovery
acceptance, representative production performance reproduction and the release
owner's signing/export/contact/SLO decisions still require their owners' records.

[test-setup.json](test-setup.json) and [host profile](scale-tiers/host-profile.json)
describe the fixture. [Post-run host inventory](post-run-host-inventory.json)
was captured after measurement and cleanup, not as contemporaneous pressure
evidence. The earlier unsuccessful AWS host-access attempt is retained in
[aws-host-availability.json](aws-host-availability.json); this continuation made
no AWS changes and inferred no instance state from unreachable SSH.

Raw `.log`/`.txt` files use a `.gz` suffix to preserve their original bytes;
command records retain their original log names. Software log archives retain
all original filenames and bytes. Private fixture credentials were checked
against retained content before staging. `SHA256SUMS` covers every retained
file except the checksum manifest itself.
