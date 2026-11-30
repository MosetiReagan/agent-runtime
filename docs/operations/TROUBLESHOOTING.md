# Troubleshooting

Start with the request ID, exact source revision, API build identity, service
journal and verification report. Preserve protected receipts and raw evidence
before changing a failed host. Never include tokens, private keys or guest data
in public issues. [Private reporting](../../SECURITY.md)

| Symptom | Diagnostic | Action |
|---|---|---|
| Missing/inaccessible KVM | `runstead doctor --json`; inspect `/dev/kvm` and provider support | Use an authorized supported host and intended service identity; never fake a device or globally change permissions |
| Missing Firecracker/Jailer or digest mismatch | Verify the signed artifact manifest and release lock | Stage the approved immutable pair; retain the failed check and requalify changed inputs |
| Read-only/missing cgroup controllers | Doctor output, service `Delegate` settings and assigned cgroup files | Correct host delegation on a dedicated node; do not disable enforcement |
| HTTP 429 `ADMISSION_LIMITED` | Admission rejection counters by class and request source | Back off using `Retry-After`; investigate floods or a shared proxy address; configure trusted proxy CIDRs deliberately |
| HTTP 503 admission saturation | Inflight counters, long streams and database acquired/max connections | Bound client concurrency; tenant, node and admin lanes are separately reserved; do not remove the limits |
| Database timeout/unavailable | Readiness, PostgreSQL logs, service/password file permissions, pool wait/timeout metrics | Restore connectivity or capacity; keep credentials in protected service files; diagnose before retrying mutations |
| HTTP 409 `DATABASE_CONFLICT` | Resource/key identity and request ID | Resolve duplicate IDs, references or a concurrent change; this is not automatically an outage |
| Resize allocation larger than confirmed size | Machine `disk` fields, operation history, node generation and journal | Keep the reservation. Retry the same target or allow reconciliation; never shrink accounting after an ambiguous expansion |
| Guest becomes FAILED after VMM loss | Protected receipt PID/start/boot identity, node journal, process/cgroup state | Let the supervisor reconcile; restart the same persistent machine after cleanup. Do not signal an unverified PID |
| Stale jail or busy cgroup | Recorded receipt, matching live process identity, `cgroup.events`, open descriptors | Investigate the owned process and drain cleanup through the supervisor. Never delete arbitrary jails or kill a guessed PID |
| Network slot/conntrack conflict | Owned namespace/TAP/nftables names, lease record and conntrack entries | Retain ownership evidence; run the runtime's cleanup/reconciliation. Requalify after repair instead of broadly flushing the host firewall |
| Fenced source cannot re-enroll/rotate | Node enabled state and hosted recovery history | Preserve fencing and investigate recovery ownership; do not bypass the guard with a new identity for the same live source |
| Node credential stops working | Compare approved digest and local token deployment; check rotation record | Complete/roll back the compare-and-swap rotation using a trusted key; preserve endpoint, capacity and enabled state |
| Stream ends without exit event | Structured error, request ID, client/guest logs | Treat as incomplete execution, inspect operation state and explicitly cancel if needed; do not infer exit 0 |
| `SOFTWARE_VERIFIED` but no KVM evidence | Report scope, incomplete infrastructure count, expected manifest | Run the dedicated host profile and strict qualification gate; software green does not refresh historical evidence |
| Database restored but billing/placement uncertain | Restored outbox, source identity, jobs, leases and post-backup changes | Keep services isolated, reapply revocations and reconcile nodes/receiver deduplication before activation |

[Recovery procedure](../deployment/CONTROL_PLANE_RECOVERY.md) ·
[Credential rotation](CREDENTIAL_ROTATION.md) ·
[Qualification semantics](../QUALIFICATION.md)
