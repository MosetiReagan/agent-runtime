# Reproducible runtime benchmarks

The historical 250-request control-plane baseline remains in
[its original evidence](../docs/audits/evidence/fenced-recovery-20261129/api-benchmark.json).
It measures a single admin route on the historical runtime and does not measure
new pooled-database performance or qualify guest/storage/concurrency behavior.

## Guest and persistence measurements

Use `scripts/benchmark_runtime.py` on an authorized dedicated qualified host.
Supply a protected host-profile JSON containing `cpu_model`, `memory_bytes`,
`storage` (device/filesystem/mount/replica details), `network`, `cache_state`, and
an approved `subject` with the exact source commit and five artifact digests from
[qualification](../docs/QUALIFICATION.md). Record CPU allocation/overcommit policy,
image/template, kernel, hypervisor versions and any competing host work. Capture
`lscpu`, memory, storage and network diagnostics alongside that profile.

```sh
python3 scripts/benchmark_runtime.py --socket /run/agent-runtime/host.sock \
  --host-profile /approved/host-profile.json --confirm-dedicated-host \
  --template default --iterations 30 --parallel 1 --payload-bytes 8388608 \
  --backups --output /evidence/runtime-c1.json
```

Repeat at approved concurrency levels (for example 1, 4 and 8) within the host's
admitted CPU/memory/disk capacity. Each run creates and destroys its own guests;
choose a disposable test tenant and retain failed cleanup for operator attention.
The report keeps every operation's duration/status, transfer byte count/rate,
errors, p50/p95, configuration, observed peak live workspaces and running binary
identity. Repeated same-target runs remain separate files; do not discard failures.

The scenarios measure request provisioning, time to first successful guest
command, guest execution, logical file upload/download, stop, checkpoint, optional
encrypted backup/restore, checkpoint restore, persistent start and restored data.
The end-to-end first-command measurement includes the create request and guest
readiness. Transfer rates are logical API payload bytes per elapsed second, not
raw block-device or physical storage throughput. Backups include the configured
key/replica path and must be labeled accordingly.

Use a fresh image/cache state for a cold run and document a repeated run's warmed
host/image cache. Persistent start is a restart of an allocated workspace. The
runtime has no warm VM-pool provisioning feature, so do not relabel persistent
start as a warm-pool result. Peak live workspaces at a tested concurrency is an
observation, not a maximum-density claim. Report resource allocation and host
pressure when searching for a safe density limit.

Cross-host recovery needs separately timed external fencing, replica availability,
control-plane reassignment and first successful recovered command/marker. Use the
fenced recovery procedure and retain its same-subject evidence. This benchmark
script deliberately does not power off a host or infer cross-host recovery from a
local checkpoint. Define RPO from the latest completed verified backup.

## API measurements

`scripts/benchmark_api.py` measures a single approved API route, refuses all
redirects, caps each response at 64 KiB and returns nonzero if any sample fails.
It reads the credential from the environment and stores per-sample durations and
failure classes. Keep its results separate from guest and storage measurements.

Publish raw reports, hardware and artifact identities, workload/input sizes,
concurrency, sample count, errors, percentile method and cleanup outcomes with
any performance claim. Require [independent reproduction](../docs/INDEPENDENT_ACCEPTANCE.md)
before closing the performance/adoption gate. No new guest benchmark result is
claimed merely because these tools were added.


The new tool's [two-guest smoke run](../docs/audits/evidence/dev6-local-20261130/runtime-benchmark.json)
passed against the exact `6c459ee` runtime, with a warmed host/image cache and
1 MiB logical file payloads. Two samples do not establish stable percentiles,
maximum density, or competitive performance. The raw report is a tool/workflow
validation input for later representative, independently reproduced runs.

## Concurrent control-plane and backlog fixture

Run the actual HTTP/admission/SQL implementation against an isolated PostgreSQL
cluster with `python3 scripts/benchmark_control_plane.py --p95-ms 250 --output /evidence/control-plane.json`. The caller
must be unprivileged and have Go and PostgreSQL server/client tools installed.
The tool binds PostgreSQL only to a private Unix directory, applies migrations,
starts controlled local TLS relay/billing receivers, and removes its cluster.
It never contacts a real compute node or billing provider.

The reference configuration has 100 tenant slots, 16 node slots, independent
relay/admin/background budgets, a 1000 ms pool-acquisition timeout, five tenants
and 100 concurrent clients. It is explicitly different from shipped conservative
defaults. Four real relayed streams occupy the complete relay lane while tenant
routes are measured; a fifth stream is rejected without consuming tenant slots.
The test then measures mixed traffic during a 100-job dispatch drain and a
100-event signed billing-outbox drain, verifies signatures/deduplication counts,
and records queue depth/age. Node results are controlled fixtures, not VM boots.
It also measures ten complete refreshes at 10,000 nodes and rejects 10,001.

Every request and nearest-rank p50/p95/p99 is retained, grouped by phase and
by tenant. A fresh-pool cold phase is reported separately. `--p95-ms` explicitly
selects the warmed local-reference budget; it is not a production SLO or an
approval on behalf of the release owner. The 250 ms example is a local regression
objective. Omitting it runs correctness-only checks for shared CI hardware.
Raw cold-start results, errors and failed trials must be retained alongside
passing trials; cold acquisition can be materially slower than warmed queries.

`make verify` runs the correctness fixture and the npm publication-content dry
run. Independently rerun representative production sizes, network paths and
storage before accepting a production threshold. Use `BenchmarkObserveParallel`
in `internal/observability` with `go test -run '^$' -bench BenchmarkObserveParallel
-benchtime=2s -count=3 -cpu=1,2` to record request-metrics overhead separately.

## Recorded dev.7 local reference — December 1, 2026

Clean `7532ae8` passed the five-tenant/100-client controlled HTTP/PostgreSQL
reference with warmed p95 latency of 75.961 ms under held relays, 99.962 ms
during dispatch drain and 88.642 ms during billing drain. All warmed aggregate
and per-tenant checks passed the explicit 250 ms local regression budget. The
cold phase and predecessor failures remain in the evidence.

Real guests completed 12 iterations at each concurrency 1/2/4 with 8 MiB logical
payloads and no errors. First-command p95 was 4.930/9.382/19.890 s respectively;
all predeclared budgets passed. Concurrency four used four declared vCPUs on two
host CPUs. The small warmed samples are local regression observations, requiring
independent representative reproduction before production acceptance.
[Configuration, raw results, budgets, failures and cleanup](../docs/audits/evidence/dev7-local-20261201-7532ae8/README.md).
