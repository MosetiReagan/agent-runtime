# Fenced hosted recovery — 2026-11-29

**External fencing, direct private TLS, off-host backup transfer, and recovery
of the same machine ID passed on two real KVM nodes.** The source EC2 instance
was stopped and its `stopped` state was observed through the EC2 API before the
control plane accepted recovery. Recovery ran on the surviving node from the
verified off-host encrypted backup. Both hosts are in one availability zone;
this does not qualify cross-AZ disaster recovery or production availability.

## Setup and transport

The test reused the dedicated `m7i-flex.large` KVM nodes, dev.5.2 runtime
package, signed dev.4 guest, and pinned Firecracker/Jailer v1.18.0. Two
temporary security-group references allowed TCP 18443 from the peer node for
the hosted control plane and TCP 19443 for the guest gateway. They were removed
after the test. No public listener or SSH tunnel carried hosted runtime
traffic. Both TLS services verified the qualification CA and host certificates.

Two 2-vCPU, 512-MiB, 2-GiB persistent guests were created, one per node. The
test verified tenant isolation, uploaded and downloaded a unique marker, and
ran authenticated guest commands over the hosted relay. A stopped guest backup
was copied to the surviving node. The 422,611,177-byte archive's SHA-256 matched
at both ends. The full sanitized gate record and API-only latency observation
are in [qualification evidence](evidence/fenced-recovery-20261129/qualification.json)
and [benchmark evidence](evidence/fenced-recovery-20261129/api-benchmark.json).

At 23:25:46 UTC, `StopInstances` moved the source from running to stopping.
At 23:26:33 UTC, a separate `DescribeInstances` read reported state code 80
(`stopped`); the source had no public address and SSH was unreachable. A
systemd condition guard was staged before the stop so the old runtime cannot
automatically rejoin if someone later starts that source instance.

After verifying the stop, the control plane disabled the source-node
enrollment. It accepted the fenced recovery request with HTTP 202 and returned
HTTP 200 for the same idempotency key. The destination completed the recovery
operation at 23:26:53 UTC. The original machine ID and pre-backup marker were
present on node 1. The file uploaded after the backup was absent, as expected
for recovery from that backup. A guest command succeeded. All 24 hosted jobs
were `DONE`; 37 usage records had 37 matching billing outbox rows. Cleanup left
zero CPU, memory, and disk reservations.

## Final host state and limits

Node 1's qualification guests were destroyed, its prior host/API configuration
was restored, and its test services were stopped. Its cleanup check observed
all 60 machine records as `DESTROYED` and no runtime processes, jails,
receipts, cgroups, sockets, network leases, namespaces, or managed firewall
rules. Node 2 was left **stopped** after the external fence, and its hosted
enrollment was disabled before recovery. It is intentionally guarded from
automatic service rejoin. Both nodes have no remaining hosted placement
reservations. Temporary security-group rules were revoked.

The measured 250-request control-plane API sample completed without errors:
39.57 ms p50, 41.61 ms p95, and 55.12 ms p99 on the recorded client. This
measures only the admin node-inventory API route. It is not a VM, disk,
concurrency, or production benchmark. Dedicated guest-performance targets and
cross-availability-zone failure remain unmeasured.

The original dev.3 provisioning, dev.4 restart, and dev.5.2 correction reports
remain historical records. This run closes the actual-node recovery and direct
private-transport gaps reported in [the two-node test](KVM_TWO_NODE_2026-11-29.md).
Independent security/licensing review, trusted production publisher keys,
production deployment acceptance, and full performance benchmarking remain
release-owner tasks.
