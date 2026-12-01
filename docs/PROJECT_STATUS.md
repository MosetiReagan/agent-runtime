# Project status

Current community version: **0.1.0**. The preceding dev.7 artifact `7532ae8` passed
25 software checks, fresh local KVM qualification, concurrent control-plane and
backlog measurements, and real-guest concurrency 1/2/4 reference budgets.
[Completion record](audits/DEV7_COMPLETION_2026-12-01.md) ·
[Raw evidence](audits/evidence/dev7-local-20261201-7532ae8/README.md).
Historical dev.6 evidence remains separate; rebuilt binaries require their own
qualification. Community publication uses the [community release checklist](RELEASE_POLICY.md).
Independent operator acceptance remains a deployment-assurance activity.

The project is now named **Runstead**. The qualification results below describe
the exact pre-rename artifacts. New builds use Runstead's public names with
legacy compatibility; see [naming details](RENAMING.md) and the November 30
software checks in [test evidence](TEST_EVIDENCE.md).

The dev.5.2 runtime passed dedicated-host single-node and two-node KVM tests
with the signed dev.4 guest. Tested behavior includes authenticated guest boot,
execution, file transfer, live filesystem growth, persistent restart, routed
allow/deny policy, ingress cleanup, encrypted backup, direct private TLS relay,
off-host restore, and same-machine-ID recovery after EC2 confirmed the source
node stopped. Full reports: [dev.5.2 KVM qualification](audits/KVM_QUALIFICATION_DEV5_2026-11-29.md),
[two-node hosted workflow](audits/KVM_TWO_NODE_2026-11-29.md), and
[fenced recovery](audits/FENCED_RECOVERY_2026-11-29.md).

The recorded software verification passed. The project owner supplied a
[second independent review of dev.6 at `afacbe6`](audits/SECOND_INDEPENDENT_REVIEW_DEV6.md)
reporting all prior Critical/High findings fixed and no new Critical/High
security/licensing findings. The follow-up at `df5863c` implements startup and
preflight, relay admission, capacity configuration, migration diagnostics,
metrics, signing-procedure and licensing-metadata remediations. Its exact
host-agent artifact has fresh [local-profile evidence](audits/evidence/dev6-local-20261201-df5863c/README.md).
Dev.7 adds measured concurrent/backlog and guest-tier local reference results.
Independent production-performance reproduction and install/upgrade acceptance
remain follow-up assurance work for deployments making those guarantees.
The KVM hosts were in one availability zone; cross-zone disaster recovery is
untested. See [release readiness](RELEASE_READINESS.md).

## Self-hosted runtime

The packaged service separates the unprivileged gateway from the root
supervisor. The supervisor verifies the gateway peer, tenant authorization
and machine ownership. Lifecycle operations use per-machine locks, a persisted
operation journal and idempotency keys. Local metadata uses atomic files or
PostgreSQL. Mutating API requests produce a durable audit record.

Firecracker starts from pinned image artifacts and a read-only bootstrap drive.
The runtime supports expiring guest credentials, a configurable workload
account, fixed-size and growing disks, stopped checkpoints, and encrypted
backups with old-key reads and replica storage. IPv4 routing supports optional
source-restricted port publication, traffic limits and policy logging.

## Hosted control plane

PostgreSQL stores tenant users, roles, keys, node enrollment, resource quotas
and operation leases. The control plane dispatches lifecycle and disk growth,
relays scoped guest traffic, publishes signed images and accepts running-time
reports. Billing deliveries use an idempotent signed outbox. Node recovery uses
a previously fenced source and an authenticated backup on the destination.
PostgreSQL and two real KVM nodes exercised placement, fenced reassignment,
off-host encrypted backup restore, operation replay, usage delivery, and
reservation release. External source-stop state was verified through EC2.

## Distribution and evidence

The repository includes Debian and RPM recipes, an SPDX package inventory,
manifest signing and activation, a Firecracker release lock, coordinated
database migrations and a reproducibility check. Non-KVM verification passed,
including the simulated developer workflow, PostgreSQL, both package formats,
and scratch signed activation and rollback. Dedicated-host acceptance evidence
is separate from the software verification results.
[Final audit](audits/FINAL_IMPLEMENTATION_AUDIT.md) · [Final test report](audits/FINAL_TEST_REPORT.md)

Fresh local-profile runs qualified exact dev.6 host-agent artifacts built from
`6c459ee` and `1d00750`, each with its recorded signed guest inputs. The first
run and corrected resource probe are [retained here](audits/evidence/dev6-local-20261130/README.md);
the current-source lifecycle, resource, recovery, evaluator, and benchmark results
are [retained here](audits/evidence/dev6-local-20261130-1d00750/README.md). Both
are local-profile evidence only and add no routed, hosted, or hardened-profile
qualification. The strict gate rejects assigning either result to another
source/artifact identity.

On December 1, the clean `df5863c` artifact passed a fresh two-guest local run:
41 lifecycle measurements, resource enforcement, process recovery, strict
evaluation, wrong-source rejection and benchmark smoke checks. The adapted
packaged host unit passed its startup gate and rejected an insufficient-storage
configuration before starting the runtime. Archive, Debian and RPM checks also
passed. All six test machines were destroyed and the test supervisor was stopped.
[Follow-up evidence and fixture corrections](audits/evidence/dev6-local-20261201-df5863c/README.md).
This remains local-profile evidence with disabled networking and a same-host
replica, not independent installation or production-performance acceptance.
