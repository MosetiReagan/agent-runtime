# Dev.7 engineering completion — December 1, 2026

Implementation `822447a`, followed by benchmark-order correction `7532ae8`, is
version `0.1.0-dev.7`. The exact clean `7532ae8` host-agent artifact passed all
25 software checks and fresh local KVM qualification. Its measured reference
workloads, failed trials and cleanup are retained in the
[dev.7 evidence record](evidence/dev7-local-20261201-7532ae8/README.md).
Historical dev.6 evidence and the owner-supplied independent review at `afacbe6`
retain their original scope; this record is an implementation disposition, not
a new independent review or an operator's acceptance signature.

| Finding | Engineering disposition | Evidence / remaining acceptance |
|---|---|---|
| Installation H-1/H-2/H-3 | Startup doctor gate, API binding, explicit enablement procedure, pidfd/systemd/identity/storage/network checks and package service-account hooks implemented | Exact-artifact positive/negative startup and package checks retained; independent install/reboot acceptance requires an operator |
| Security S-1/S-2/S-7 | Dedicated relay admission/pool, bounded configurable capacity and explicit initialization errors | Held-relay mixed HTTP/PostgreSQL fixture, lane saturation and field-specific configuration tests passed |
| Security S-3 / licensing N-1 | `go mod tidy` produced no dependency/checksum change | Transitive/test checksums retained; module graph and dependency scan verified |
| Security S-4 | Atomic request counters, duration histograms and request-metrics benchmark | Raw one/two-CPU observations retained; no physical-network latency claim |
| Security S-5 | Refresh capped at 10,000 nodes with configurable interval | Ten PostgreSQL refreshes measured 27.816–31.636 ms; 10,001-node rejection passed |
| Security S-6 / installation H-4 | Filename-specific digest mismatch and exact migration version-row convention | PostgreSQL apply/rerun, wrong-digest and wrong-version negative tests passed |
| Licensing M-1/L-1 | Repository-wide Apache-2.0 LICENSE/NOTICE and first-party header policy | Third-party and guest/kernel notices preserved |
| Licensing L-2/L-3 | Optional DCO sign-off policy; declared SPDX module licenses pinned to exact version and license-file SHA-256 | Unknown/unreviewed licenses remain NOASSERTION; release checks validate distributed declarations |
| Licensing L-4 | Distribution review procedure documented | Jurisdiction/distributor-specific export assessment belongs to the release owner |
| Licensing N-2/N-3/N-4/N-5 | Stable-package maintainer override, systemd/RPM hooks, compatibility branding and TypeScript publication checks | Stable publication needs an approved maintainer contact; npm dry-run does not publish |
| Signing G-1/G-2/G-3 | Offline ceremony, escrow/fingerprint/revocation/HSM guidance and relay/billing cutover procedures documented | Production key custody, approved fingerprints and actual receiver cutover require their owners |
| Security M-6 / action 7 | Manifest/capability fuzz targets and actionable node/control-plane/capacity errors, including Unix socket length | Fuzz, race and configuration checks passed |
| Installation actions 6/8 and observations | Protected bootstrap/libpq/header-file examples, Go prerequisites, RPM/systemd, Docker migration/verification, prefix removal, first-boot permissions, qualification socket and restricted resolver checks | Automated software/package/prefix checks passed; guided fresh-host acceptance remains external |
| Performance | Five-tenant concurrent HTTP/SQL, held relay, dispatch/billing queues, 10,000-node refresh, metrics overhead and real-guest concurrency tiers measured | Local reference budgets passed; representative production SLO adoption and independent reproduction remain owner/operator work |

## Measured scope

The control-plane reference used 100 concurrent clients and five tenants against
actual HTTP/admission/PostgreSQL, with controlled relay/node/billing fixtures.
Warmed p95 latency was 75.961 ms with saturated relays, 99.962 ms during a
100-job dispatch drain and 88.642 ms during a 100-event billing drain. All warmed
aggregate and per-tenant checks passed the explicitly selected 250 ms local
reference budget. The separately retained cold phase is not an adopted SLO.

Real-guest tiers completed 12 iterations each at concurrency 1, 2 and 4 with
8 MiB logical file payloads. First-command p95 was 4.930 s, 9.382 s and 19.890 s
respectively. All predeclared local budgets passed. Concurrency four used four
declared vCPUs on a two-CPU host, explicitly 2:1 overcommit. These small warmed
trials establish a bounded regression reference, not maximum density, physical
storage throughput or independent performance acceptance.

All 41 lifecycle measurements, live resource enforcement, owned-process recovery,
exact-artifact qualification, wrong-source rejection, startup-gate rejection and
a separate backup/restore smoke benchmark passed. All 42 successful-run machines
were destroyed; no live jail or process receipt remained. The test service was
stopped and removed. Earlier benchmark and overlapped-load failures remain in
the evidence with their corrections and subsequent results.

## Release handoff

Engineering implementation and local measurement are complete for this artifact.
The remaining external records are independent guided install/upgrade/reboot/
recovery acceptance, a release owner's signing/export/contact/SLO decisions,
independent production-performance reproduction and fresh qualification for any
other intended deployment profile. The historical independent review cannot
attest to later code automatically.

The local profile used disabled networking and a same-host backup replica. No
fresh routed, hosted, hardened or cross-zone qualification is claimed. The prior
attempt to reach another host recorded expired AWS login and unreachable SSH;
this continuation did not attempt sign-in or change AWS resources. No instance
state, fencing event or hosted-profile success is inferred from those failures.

Use [independent acceptance](../INDEPENDENT_ACCEPTANCE.md) to collect the missing
operator evidence and [release readiness](../RELEASE_READINESS.md) for the current
release gates. No stable release tag or production signing approval is created
by this completion record.
