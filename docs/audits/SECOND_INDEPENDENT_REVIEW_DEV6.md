# Second independent review — 0.1.0-dev.6

Received from the project owner on December 1, 2026. The supplied report is titled
“Runstead — Second Independent Review (v0.1.0-dev.6 @ afacbe6)”; the reviewer is
identified by role as “senior tech review / infrastructure engineering audit”.
No personal reviewer name or review completion date was supplied. This record
summarizes that external report and the repository evidence relevant to its
disposition; it does not claim a new independent audit of subsequent commits.

## Reviewed scope and conclusion

The reviewer reports a fresh clone and comparison of 450 changed files
(+33,168/−1,202) against the first review at `7e1f96c`. The reviewed revision is
`afacbe61ae844523657899f5b8c7001dca185e48`. The scope includes prior findings,
security, licensing/provenance, production signing design, installation acceptance
and performance qualification.

The review finds every prior Critical and High finding fixed. Its security
verdict is **“no new exploitable finding”**; its licensing verdict is **“no
Critical or High findings”**. Independent security and licensing review has
therefore been supplied for this revision. The report identifies open remediation
and operational acceptance work; it is not an unconditional production release
approval. In the reviewer's words, the remaining risk has shifted from
“code flaws” to “unproven operational claims”.

## Qualification evidence added after the reviewed revision

The report correctly requires fresh qualification instead of inheriting dev.5
results. Later exact dev.6 artifacts built from `6c459ee` and `1d00750` passed the
local profile. The [latest retained run](evidence/dev6-local-20261130-1d00750/README.md)
records 41 lifecycle measurements with two concurrent guests, resource and
owned-process recovery probes, strict evaluation and a benchmark smoke run.

This addresses the absence of local-profile dev.6 evidence for those artifacts.
The run used disabled guest networking and a same-host backup replica. Current
routed, hosted, hardened, cross-zone and production-performance claims still
require their own evidence. Later rebuilt artifacts need qualification tied to
their own source and binary identities.

## Remaining findings from the supplied report

The dispositions below reflect the supplied report before follow-up remediation.
The remediation update below records later source changes and their narrower
qualification. The report reuses some identifiers between tracks; each
identifier below is qualified by its track.

| Track / finding | Required follow-up | Disposition |
|---|---|---|
| Installation H-1 | Replace the host service's `/dev/kvm` condition-skip behavior with a failing startup gate, preventing an API-only half-install | Open |
| Installation H-2 | Explicitly enable configured services across reboot and document the packaging/startup choice | Open |
| Installation H-3 | Extend doctor for pidfds, packaged systemd requirements, UID/GID collisions, disk headroom and functional network prerequisites | Open |
| Security S-1 | Isolate long relayed streams from ordinary tenant admission capacity, or enforce tenant concurrency limits | Open; availability/fairness |
| Security S-2 | Configure admission/pool limits, rates and polling; document the capacity model | Open |
| Security S-3 / licensing N-1 | Investigate and tidy module checksums, retaining dependencies required by the actual module graph | Open |
| Security S-4 | Measure/reduce request-metrics contention and add latency histograms | Open |
| Security S-5 | Bound node-admission refresh costs at larger fleet sizes; consider differential refresh | Open |
| Security S-6 / installation H-4 | Give digest mismatches explicit migration errors and enforce the migration version-row convention | Open; reviewer confirms existing migrations are transactional and rerun-safe |
| Security S-7 | Handle fallback admission-constructor errors explicitly | Open |
| Licensing M-1 / L-1 | State the first-party copyright holder and document or add SPDX headers | Open; no Critical/High licensing finding |
| Licensing L-2 / L-3 / L-4 | Consider contribution sign-off, enrich SBOM license/download metadata, and document standard-cryptography export considerations | Open |
| Licensing N-2 / N-3 / N-4 / N-5 | Resolve package maintainer metadata, RPM documentation/Obsoletes details and stale branding text; review TypeScript archive inclusion before npm publication | Open |
| Signing G-1 | Document offline key generation, escrow, fingerprint publication/pinning, revocation certificates and lost-key recovery | Open; production key ceremony/ownership is not established by design review |
| Signing G-2 / G-3 | Complete relay/billing rotation instructions and document an HSM-backed signing option | Open |
| Performance | Add concurrent mixed-route and backlog-drain benchmarks, scale-tiered guest runs, latency/boot/queue metrics and approved thresholds | Open; current samples are observations and smoke tests |
| Security M-6 / action 7 | Add manifest/capability fuzz targets and actionable field-specific configuration errors | Open; existing parser fuzzing is partial |
| Installation / action 6 | Add worked control-plane bootstrap and protected libpq service configuration examples | Open |
| Installation / action 8 | Correct Go prerequisites, RPM unit/dependency handling and Docker verify/migrate instructions | Open |
| Installation / additional observations | Clarify prefix install/uninstall, first-boot secrets/manifests, psql prerequisites, CLI/qualification commands and restricted-profile resolver checks | Open |

The reviewer proposes tenant p95 below 250 ms at 100 concurrent requests across
five tenants as an example target. It has not been adopted or demonstrated as
a Runstead SLO. The report also calls for backlog depth/age measurements,
representative storage sizes, repeated recovery timing and independent guided
installation after the startup fixes.

## Release decision

Record independent review as received, with findings open. Prioritize the
installation startup failures and stream admission isolation before another
dedicated-host readiness claim. Complete capacity/performance acceptance,
production signing procedures and the remaining licensing/install documentation
before hosted/billing release acceptance. Retain an independent guided
install/upgrade/recovery record and a release owner's decision for the intended
artifact/profile.

[Release readiness](../RELEASE_READINESS.md) tracks these gates separately from
review completion. [Independent operator acceptance](../INDEPENDENT_ACCEPTANCE.md)
remains the procedure for collecting actual operational acceptance evidence.

## Remediation update on the follow-up branch

The follow-up implementation addresses the highest-priority code and procedure
items in this report:

- The host unit now runs the full `runstead doctor` gate before starting, the API
  is bound to the host unit, and the self-hosted procedure explicitly enables
  both units across reboot. Doctor now probes pidfds, systemd 254+, configured
  UID/GID range collisions, storage headroom and routed nftables/conntrack tools.
- Relayed guest operations have a dedicated admission lane and pool. Admission
  and pool budgets, rates, bursts, timeouts and refresh interval are configurable
  with bounded defaults; the capacity model is documented in
  [CAPACITY.md](../operations/CAPACITY.md). Node refresh is capped at 10,000 rows.
- Migration apply rejects files that do not record their version row and reports
  the migration filename on digest mismatch. Configuration decode errors now
  identify the underlying JSON or required field failure.
- Metrics use atomics for request counters and expose cumulative HTTP duration
  histogram buckets. `go mod tidy` was run; the module graph produced no further
  checksum diff. The package adds a first-party copyright notice, systemd/RPM
  metadata and the SBOM includes Go module package URLs where versions exist.
- Credential procedures now cover relay and billing keys and include an offline
  release/image key ceremony, fingerprint pinning, revocation and HSM-backed
  signing guidance. Existing manifest and capability fuzz targets were verified.

These changes are source-level remediation at `df5863c`. On December 1, its exact
clean host-agent artifact passed fresh local-profile qualification: 41 lifecycle
measurements with two concurrent guests, resource enforcement, process recovery,
strict evaluation and a benchmark smoke run. An adapted packaged host unit
passed its doctor gate and rejected an insufficient-storage configuration before
starting the runtime. Archive, Debian and RPM checks also passed.
[Retained follow-up evidence and fixture corrections](evidence/dev6-local-20261201-df5863c/README.md).

This is fresh local evidence, not inherited KVM qualification or a new independent
review. Guided operator acceptance, installation/reboot acceptance and the other
intended profiles still require their own records. Concurrent load, backlog-drain
and scale-tiered performance thresholds remain open because they require
representative measurements and approved objectives.

## Dev.7 engineering disposition — December 1, 2026

The later `822447a` implementation and `7532ae8` benchmark-order correction
complete the additional configuration, installation, distribution and measurement
follow-ups. All 25 software checks and fresh exact-artifact local KVM
qualification passed. Measured five-tenant concurrent HTTP/PostgreSQL and
dispatch/billing drains passed an explicit 250 ms warmed local p95 reference;
36 guest iterations at concurrency 1/2/4 passed predeclared local budgets.
Failed trials, raw measurements and cleanup are retained.

[Finding-by-finding engineering disposition](DEV7_COMPLETION_2026-12-01.md) ·
[Dev.7 evidence](evidence/dev7-local-20261201-7532ae8/README.md).
These implementation results do not change the supplied review's historical
scope. Independent guided install/upgrade/reboot/recovery, representative
production-performance reproduction, release-owner signing/export/contact/SLO
decisions and fresh evidence for other profiles still require their own records.
