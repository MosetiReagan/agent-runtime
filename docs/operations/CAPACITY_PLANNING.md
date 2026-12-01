# Capacity planning

Reserve CPU, guest memory, per-machine VMM overhead and disk headroom before
hosting workloads. The local node caps declared CPU and memory and can cap
logical disk allocation through `max_disk_gb`. When
`reserve_disk_space` is enabled, new raw VM disks are copied without reflinks
and use filesystem preallocation. Plan capacity for the independent checkpoint,
backup and replica stores. Hosted nodes and organizations can declare disk GiB
limits as part of enrollment and quota configuration.

Run the lifecycle qualification harness only on an approved test node. It
records actual measurements for create and readiness, execution, file I/O,
persistent restart, checkpoint restore, optional backup recovery and live disk
growth. Set a second authorized test tenant's key to check tenant scope.

```sh
python3 scripts/qualify_runtime.py --socket /run/agent-runtime-supervisor/host.sock --iterations 5 --parallel 2 --output qualification.json
```

Increase concurrency within the node's configured capacity to measure admission,
latency and cleanup. Preserve the raw JSON, installed version, KVM qualification
results and host settings when reporting a trial. [Hardware requirements](../deployment/HARDWARE_REQUIREMENTS.md)
