# Machine lifecycle — proposed contract

Status: NOT_IMPLEMENTED.

| From | Permitted next states |
|---|---|
| CREATING | STARTING, FAILED, DESTROYING |
| STARTING | RUNNING, STOPPING, FAILED, DESTROYING |
| RUNNING | STOPPING, FAILED, RECOVERING |
| STOPPING | STOPPED, FAILED, DESTROYING |
| STOPPED | STARTING, DESTROYING |
| SUSPENDED | STARTING, FAILED, DESTROYING |
| FAILED | RECOVERING, DESTROYING |
| RECOVERING | RUNNING, STOPPED, FAILED, DESTROYING |
| DESTROYING | DESTROYED, FAILED |
| DESTROYED | none |

SUSPENDED is reserved and unreachable until full memory/device-state snapshots
are separately qualified. Filesystem checkpoints do not suspend machines.
Persist each transition with a monotonic generation and compare-and-swap. Store
tenant/operation/idempotency-key uniqueness and normalized request digest;
repeated keys with different bodies conflict. Preserve terminal operation results.

Record CREATING before allocating. RUNNING requires authenticated guest readiness
bound to machine, boot nonce and supported protocol. VMM death cannot leave
RUNNING. Stop uses graceful shutdown then bounded escalation. Destroy completes
only when owned resources are gone or retained by an authorized policy. Reconcile
interruptions by durable resource manifests; never delete unowned host resources.
Tests for concurrency, duplicate operations, process death and restart are absent.
