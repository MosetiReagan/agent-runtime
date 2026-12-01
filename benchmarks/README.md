# Benchmark tools

Runstead includes tools for measuring guest lifecycle behavior and control-plane request handling. Treat results as measurements of the named machine, artifacts, configuration, workload, and date. Do not present a small local run as a production service-level objective or a maximum-density guarantee.

## Guest lifecycle

Run the runtime benchmark only on an authorized dedicated KVM host. It creates and destroys test machines. Use a disposable tenant and retain reports in protected operator storage.

    python3 scripts/benchmark_runtime.py --help

A run requires the host socket, an approved host profile, and an output path. The report records artifact identities, configuration, operation results, transfer sizes, durations, and failures. Logical API transfer rates are not physical storage throughput.

## API and control-plane measurements

The API benchmark measures one configured route and records each sample. Review its help output before running it against a live deployment.

    python3 scripts/benchmark_api.py --help

The control-plane benchmark starts an isolated local PostgreSQL fixture and measures bounded mixed-route, relay, and backlog behavior. It does not contact a production node or billing provider.

    python3 scripts/benchmark_control_plane.py --help

For any published performance result, state the host and software versions, artifact hashes, workload, input sizes, concurrency, sample count, latency method, errors, and cleanup outcome. Reproduce the result on representative hardware before using it for capacity or availability commitments.
