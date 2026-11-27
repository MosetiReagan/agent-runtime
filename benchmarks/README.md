# Benchmark qualification

No performance results exist. `scripts/benchmark_api.py` records real HTTP request
latency only against an operator-provided running API; it does not invent boot,
command or concurrency measurements. Real VM boot/readiness, command overhead,
storage latency/throughput, checkpoint/restore, concurrency, cleanup and failure
recovery still require dedicated benchmark scenarios and qualified infrastructure.
Targets remain targets. Publish hardware/software versions, sample counts,
percentiles, raw data and failures before making any performance claim.
