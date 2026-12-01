# Community release scope and deployment assurance

Current community version: **0.1.0**. Community publication and qualification
of a particular production deployment are separate decisions. Publishing this
open-source release does not require a hosted AWS fleet, commercial support
identity, independent operator sign-off or a production SLO. The
[release policy](RELEASE_POLICY.md) defines the community checklist.

## Community release checklist

| Item | Release requirement |
|---|---|
| Source and license | Tagged source, Apache-2.0 LICENSE/NOTICE and applicable dependency notices |
| Software verification | Passing build, race/unit/integration/SDK/package/reproducibility/security checks from the committed candidate |
| Installation | Verified downloadable archive, prefix installation, version/help and package contents; document service/image prerequisites |
| Integrity | SHA-256 checksums, detached signature and published project verification key |
| Documentation | Supported platforms, usable quickstart, known limitations, changelog and private vulnerability-reporting route |
| Evidence | Final artifact identities and actual command outcomes in the release's `release-verification.json` and supporting logs |

The public project signing key is [retained here](RELEASE_SIGNING_KEY.asc).
Its fingerprint is `720BE421C612EFBEE1A5490A6E5FDAD0D4046BD3`. It authenticates
community release manifests through the project repository; no independent
publisher identity certification or hosted-service guarantee is implied.

## Supported distribution and deployment scope

The packaged host runtime targets **Linux amd64**, KVM, cgroup v2, pidfds and
systemd 254+. The prefix installer copies binaries without enabling services.
Start with the [standalone self-hosted guide](deployment/SELF_HOSTED.md).
The runtime/archive, Debian/RPM packages and SDK packages include the same
version. Guest images, kernels, Firecracker and Jailer are operator-supplied
and must match the configured trusted manifest.

The original guest configuration deliberately permits root commands inside
the microVM. Optional routed networking, multi-node control-plane/recovery and
restricted guest/host hardening profiles require validation for the intended
deployment. Example hardening files are not silently promoted to qualified
defaults. [Hardening profiles](deployment/HARDENING_PROFILES.md).

No managed-service availability/response SLA, maximum-density claim, physical
storage-throughput guarantee or cross-zone recovery promise is made. Pre-1.0
APIs and operational interfaces may change; consult the changelog before
upgrading and preserve configuration/data backups.

## Evidence and its limits

All historical evidence remains tied to its exact source, host binary and guest
inputs. A later binary does not inherit an earlier artifact's hardware verdict.
The v0.1.0 release attaches its final software/installation and local-profile
results, identities and raw command logs. Refer to those assets for the final
candidate rather than treating a version change as a new independent audit.

The immediately preceding clean dev.7 host artifact `7532ae8` passed all
25 software checks, 41 lifecycle measurements, cgroup/seccomp/Jailer resource
checks, owned-process recovery, strict local qualification and negative
wrong-source/startup checks. Five-tenant/100-client HTTP/PostgreSQL with held
relays and dispatch/billing backlogs passed an explicit 250 ms warmed local
p95 reference; 36 guest iterations at concurrency 1/2/4 passed their declared
budgets. These small warmed trials are local regression references.
[Dev.7 evidence and failed trials](audits/evidence/dev7-local-20261201-7532ae8/README.md) ·
[Engineering dispositions](audits/DEV7_COMPLETION_2026-12-01.md).

Earlier dev.5.2 artifacts passed dedicated single-node/routed and two-node
private-TLS/off-host-backup/fenced recovery tests on November 29, 2026. Both
hosts were in one availability zone. These records do not establish the same
profile for current binaries.
[Single-node](audits/KVM_QUALIFICATION_DEV5_2026-11-29.md) ·
[Two-node](audits/KVM_TWO_NODE_2026-11-29.md) ·
[Fenced recovery](audits/FENCED_RECOVERY_2026-11-29.md).

The project owner supplied an independent security/licensing review of
`afacbe6`, reporting no new exploitable security finding and no Critical/High
licensing finding. Subsequent engineering dispositions are recorded separately;
no new independent audit is inferred.
[Supplied review](audits/SECOND_INDEPENDENT_REVIEW_DEV6.md).

## Follow-up deployment assurance

Operators offering production or hosted-service guarantees should validate
their selected artifact/image/hardware/network combination, recovery objectives,
credential rotation, installation/reboot and upgrade/rollback behavior under
representative load. The [independent acceptance procedure](INDEPENDENT_ACCEPTANCE.md)
is available for that work. Independent reproduction, external audits and
additional profile qualification are valuable follow-up activities; their
absence alone does not block community publication.

Historical failed dev.3/dev.4 and later trial records remain available in
[test evidence](TEST_EVIDENCE.md). This scope change does not turn an unexecuted
test into a pass or alter those records.
