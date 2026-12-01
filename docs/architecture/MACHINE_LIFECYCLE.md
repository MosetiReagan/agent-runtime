# Machine lifecycle

| From | Permitted next states |
|---|---|
| CREATING | STARTING, FAILED, DESTROYING |
| STARTING | RUNNING, STOPPING, FAILED, DESTROYING |
| RUNNING | STOPPING, FAILED, RECOVERING, DESTROYING |
| STOPPING | STOPPED, FAILED, DESTROYING |
| STOPPED | STARTING, DESTROYING |
| SUSPENDED | STARTING, FAILED, DESTROYING |
| FAILED | STARTING, STOPPING, RECOVERING, DESTROYING |
| RECOVERING | RUNNING, STOPPED, FAILED, DESTROYING |
| DESTROYING | DESTROYED, FAILED |
| DESTROYED | Terminal |

The node writes machine metadata and the provisioned process identity before
allowing Jailer to launch. A published identity includes the host boot ID and
the process start time. The supervisor uses a Linux pidfd to signal that process.
A guest becomes RUNNING after its cgroup is checked and it answers an
authenticated readiness request. After host-agent restart, a surviving recorded
VMM can be reattached after the guest answers again.

Stop requests guest shutdown before using host signals. Once the process exits,
the runtime releases networking and the empty cgroup and clears transient jail
files. Stop and start preserve the disk. Destroy removes the machine directory.
The daemon can resume an interrupted stop or destroy using the saved metadata.

SUSPENDED is reserved for a separately qualified memory and device-state snapshot
implementation. Filesystem checkpoints use stopped disks. Backend concurrency,
qualify restart adoption and interrupted cleanup on the target host before relying on them operationally.

The engine serializes lifecycle and stopped-disk operations per machine. Create
admission is coordinated at the node level. A lifecycle request can provide an
Idempotency-Key, and hosted jobs always use their durable job ID. The active
operation and restart phase are persisted before work, and the outcome is
published before clearing the active pointer. The local operations endpoint
returns recent history without key material.
