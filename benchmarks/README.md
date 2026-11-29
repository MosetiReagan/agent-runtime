# Benchmark qualification

The first real control-plane API baseline is recorded in
[the evidence file](../docs/audits/evidence/fenced-recovery-20261129/api-benchmark.json):
250 of 250 node-inventory requests succeeded on the qualified workspace host.
Latency was 39.57 ms p50, 41.61 ms p95 and 55.12 ms p99. This measures one
admin API route only.

It is not a VM boot, guest command, storage, checkpoint/restore throughput,
concurrency, or capacity benchmark. Those still need dedicated scenarios,
hardware details, sample counts, raw results, and explicit targets.
