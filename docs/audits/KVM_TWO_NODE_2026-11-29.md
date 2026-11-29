# Two-node hosted and off-host transfer qualification — 2026-11-29

**Second-host nonrouted and routed KVM qualification: PASSED. Two-node hosted
workflow: PASSED. Planned off-host encrypted transfer and restore: PASSED.
External fenced failover: BLOCKED_INFRASTRUCTURE.** The direct private
control-plane TCP probe timed out; the hosted checks used verified TLS carried
through authenticated SSH forwarding. This run does not establish production
release approval or availability-zone disaster recovery.

## Artifacts and environment

Both dedicated test hosts are Ubuntu 24.04.5 LTS amd64 EC2 `m7i-flex.large`
instances with 2 logical CPUs and approximately 8 GiB RAM in `eu-north-1a`.
The second host runs kernel `7.0.0-1018-aws`, systemd 255, and a 77 GiB ext4 root
volume with approximately 75 GiB initially available. KVM API 12 and
`KVM_CREATE_VM` passed under root, followed by actual jailed guest boots.
The second SSH key's permissions were corrected from 0644 to 0600.

The harness checkout was `a7691b6e3838d39a47e3b03c88486b39c854d70e` on the
workspace's `qualification/kvm-dev5-recovery` branch. Both hosts used the same
`0.1.0~dev.5.2` Debian package built from runtime fix commit
`a6da73c3e2003dd292d44f95cb508ab41750d18c`. No runtime binary change was required.
The original signed dev.4 guest, kernel, and pinned Firecracker/Jailer 1.18.0
pair were reused. Package verification and signed artifact verification passed
after testing on both hosts.

```text
a13bbbc00622c73e1abe0cc085ed9446120382127b798504026b5fd00a1a80e6  agent-runtime_0.1.0~dev.5.2_amd64.deb
11f42e2f947512ea9a26b252036bfaa55d0ef6c115dbedffe369bddfe1deeaf9  signed dev.4 guest bundle
00f2a4033fe0a519b63fd68346f9ffaa40149c439a64f15a25ffcb3b84bf29bd  rootfs.ext4
```

[Second-host doctor](evidence/kvm-two-node-20261129/doctor.json) ·
[Installation provenance](evidence/kvm-two-node-20261129/provenance.json) ·
[Node 1 final provenance](evidence/kvm-two-node-20261129/node1-posttest-provenance.json) ·
[Node 2 final provenance](evidence/kvm-two-node-20261129/node2-posttest-provenance.json)

The prior [dev.5.2 single-host report](KVM_QUALIFICATION_DEV5_2026-11-29.md)
and all failed dev.4 evidence remain intact. Its 16 software checks were not
rerun for this documentation/evidence addition; no runtime source changed.

## Second-host observed gates

Both complete suites used `--iterations 2 --parallel 2 --memory 512 --resize-to 3`.
The routed suite added the isolated allow/deny fixture and `--backups`.

| Gate | Result | Observation |
|---|---|---|
| KVM and privileged hardware preflight | PASSED | API 12, empty VM creation, then actual signed guest boot |
| Guest creation and authenticated readiness | PASSED | 2/2 in each complete suite |
| Command execution, upload/download and tenant isolation | PASSED | 2/2 in each suite |
| Live disk and ext4 growth | PASSED | 2 to 3 GiB, 2/2 in each suite |
| Persistent start, checkpoint restore, restart and marker data | PASSED | 2/2 in each suite |
| Cgroup resource enforcement and process recovery | PASSED | Native helpers passed both suites |
| Routed guest egress allow/deny | PASSED | Both endpoints first answered independent allowed/denied clients |
| Encrypted backup and restore | PASSED | 2/2 in the routed suite |
| Published ingress source allow/deny | PASSED | Allowed client read marker; blocked client failed |
| Immediate published-flow cleanup | PASSED | Zero remaining guest flows after destroy |
| Guest and isolated fixture cleanup | PASSED | No active allocations, VMMs, jails, receipts, guest cgroups or managed network resources |

The nonrouted run began at **08:52:29 UTC**, took **71.321 seconds**, and make
exited **2 solely for the expected network NOT_RUN gate**. The routed run began
at **08:54:59 UTC**, took **97.238 seconds**, and exited **0**. Structured
reports and measurements were inspected after both runs.

[Nonrouted report](evidence/kvm-two-node-20261129/node2-nonrouted/verification/report.json) ·
[Routed report](evidence/kvm-two-node-20261129/node2-routed/verification/report.json) ·
[Ingress and flow cleanup](evidence/kvm-two-node-20261129/node2-ingress/results.json)

## Two-node hosted and planned transfer checks

A separate PostgreSQL 16 cluster, protected control-plane credentials, a short
lived test CA, per-service TLS certificates, and an Ed25519 relay key were
provisioned. Two test organizations and separate node credentials were enrolled.
Both nodes reported online. TLS certificate verification remained enabled.

A connection from node 2 to node 1's private TCP port 18443 timed out while the
local authenticated HTTPS readiness check returned 200. The qualification used
SSH forwarding for node 2's outbound control-plane requests and return gateway
traffic. Node 1's local private HTTPS path was direct. No security-group rule was
changed. The direct inter-host private HTTPS path remains unqualified.
[Transport scope](evidence/kvm-two-node-20261129/transport-scope.json)

The hosted test created one 2-vCPU, 512 MiB, 2 GiB persistent guest on each node,
then a third replacement guest on node 1. It observed:

- Placement on both enrolled nodes and create idempotency.
- Cross-organization access denied with HTTP 404 and quota excess denied with
  `TENANT_QUOTA`.
- Signed relay authorization, execution, upload and download on both nodes.
- Queued stop/start/restart completion with persistent marker data.
- An encrypted backup made from the stopped guest on node 2.
- An unfenced recovery request rejected as `INVALID_RECOVERY_REQUEST`; no
  `source_fenced: true` assertion was submitted.
- An operator SSH copy of that archive into node 1's protected `replica_root`.
  Source/destination SHA-256 matched:
  `791f4dc281cf2dbbdd2b44a34f33166d19a9d299f0df485cd742741e325039c7` (422,611,177 bytes).
- A replacement guest allocated on node 1. The source guest was then destroyed,
  its enrollment disabled, and node 2's API/supervisor stopped before restore.
- Corruption of the copied archive rejected with HTTP 409 `RESTORE_FAILED`.
  Starting the replacement proved its pre-restore marker was unchanged.
- Restoration from the repaired off-host replica while the local primary archive
  was absent. The replacement booted and returned the original source marker.
- All three hosted guest records destroyed and both nodes' CPU, memory and disk
  placement reservations released.

The operator copied the archive through SSH; this run exercises native restore
from an off-host copy after planned source decommissioning. Both EC2 instances
remained powered on. The source service stop and guest deletion do not supply
external power fencing or prove recovery from an inaccessible host.

The final queue contained **17 jobs, all DONE**. There were
**28 usage records** totaling **445,434 CPU-ms** and
**114,031,104 MiB-ms**, with **28 matching billing
outbox rows** in the final durable snapshot. The workflow completion snapshot
preceded the last heartbeat usage delta; the final tenant usage API totals
match the durable snapshot. The audit
snapshot contained **44 events** before final enrollment disablement.
No external billing-delivery receiver was exercised.
[Final gates](evidence/kvm-two-node-20261129/hosted/results.json) ·
[Jobs](evidence/kvm-two-node-20261129/hosted/jobs.json) ·
[Audit](evidence/kvm-two-node-20261129/hosted/audit.json) ·
[Tenant usage API](evidence/kvm-two-node-20261129/hosted/usage-api.json)

### Retained collector and setup attempts

The first collector waited only for `RUNNING` after queuing a restart. Hosted
lifecycle enqueueing retains the old machine state until the job completes;
its immediate guest read returned `GUEST_UNAVAILABLE`. The recorded restart
later reported `SUCCEEDED` and both source markers matched. The corrected
collector waits for the specific new operation to succeed, then checks machine
state. The entire stop/start/restart stage and subsequent transfer checks passed
with that wait. The first attempt and its operation history are preserved. The
[deployment guide](../deployment/CONTROL_PLANE.md) now explains operation polling.

The fresh-host installer initially omitted creating `/etc/agent-runtime`.
After verifying the package and staged signed inputs, configuration resumed with
the retained generated credentials. This was an operator setup error; the
installation attempt is preserved separately.

## Remaining external fencing gate

EC2 dry runs returned HTTP 403 `UnauthorizedOperation` for both
`ec2:DescribeInstances` and `ec2:StopInstances` on the dedicated second-node
instance role. The surviving workspace host had neither an instance role nor
local AWS profiles. No external stop was attempted. Same-machine-ID hosted
recovery after a verified infrastructure fence remains
**BLOCKED_INFRASTRUCTURE**.
[Fencing preflight](evidence/kvm-two-node-20261129/fencing-preflight.json)

To run that gate, provide approved AWS API access from the surviving node or
operator fixture: `ec2:StopInstances` scoped to the dedicated source, plus
`ec2:DescribeInstances` to observe the stopped state. Controlled later startup
needs separate `ec2:StartInstances` authorization. Start recovery only after the
completed external fence has been verified, disable the source enrollment,
restore from the protected off-host archive, and keep the old source offline
until stale guest ownership is decommissioned. The existing recovery procedure
requires a new node identity and ownership state before rejoin.

## Final cleanup and retained state

At **2026-11-29T09:01:05.283738+00:00**, node 1's **60** historical machine
records were all DESTROYED; at **2026-11-29T09:01:06.675124+00:00**, node 2's
**10** records were all DESTROYED. Both hosts had no test VMM or
Jailer, receipt, per-machine jail, private guest socket, guest cgroup, network
lease, isolated namespace or managed packet rules. The test backup files were
removed after their hashes were recorded. IPv4 forwarding was restored to 0.

Both test enrollments ended disabled. API and supervisor services are stopped on
both hosts, original host/API configurations are restored, and temporary service
overrides were removed. The control plane, private PostgreSQL cluster and SSH
forwarding are stopped, and their qualification listeners are absent. The
verified dev.5.2 package and signed guest remain installed on both hosts. Both
EC2 instances remain running. Root-only test fixtures/credentials and the
stopped database cluster remain outside the repository for controlled reruns.

[Node 1 cleanup](evidence/kvm-two-node-20261129/node1-final-cleanup.json) ·
[Node 2 cleanup](evidence/kvm-two-node-20261129/node2-final-cleanup.json) ·
[Control-plane cleanup](evidence/kvm-two-node-20261129/final-control-cleanup.json) ·
[Evidence index](evidence/kvm-two-node-20261129/README.md)

Raw evidence is retained at `/home/ubuntu/kvm-two-node/evidence`. Public/private
host addresses and AWS identifiers were redacted in committed exports. Exact
API/node/database credentials, the shared backup key, receipt tokens and private
PEM keys were checked before export; none was found. `SHA256SUMS` covers the
final evidence exports. Documentation contracts and whitespace checks pass.
