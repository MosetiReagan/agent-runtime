# Test evidence

Observed: 2026-11-27T10:11:57.946470+00:00

Commands/stdout/stderr/exit codes: [checks.json](evidence/checks.json). Actual host
observations: [initial-host.json](evidence/initial-host.json); runtime preflight:
[doctor.json](evidence/doctor.json), [Firecracker](evidence/firecracker-preflight.json).

| Check | Result | Exit |
|---|---|---|
| gofmt | PASSED | 0 |
| go_version | PASSED | 0 |
| go_test_race | PASSED | 0 |
| go_vet | PASSED | 0 |
| go_build | PASSED | 0 |
| doctor_json | BLOCKED | 1 |
| doctor_human | BLOCKED | 1 |
| doctor_missing_storage | PASSED expected fail-closed exit (host report remains unsupported) | 1 |
| non_linux_build | PASSED | 0 |
| python_tests | PASSED | 0 |
| python_compile | PASSED | 0 |
| storage_probe | PASSED | 0 |
| firecracker_preflight | BLOCKED | 2 |
| python_tests_after_review | PASSED | 0 |

The first Python suite contained a redundant socketpair with an unclosed endpoint.
Review removed it and reran the suite with ResourceWarning promoted to error; the
original and corrected results are both retained. Only the corrected suite is the
current gate. CLI fixtures exercise output/exit policy, not actual hardware.

Actual scratch file modification/integrity/reflink results are in storage_probe
stdout. This does not prove guest persistence, checkpoint authorization, crash
consistency, cgroup enforcement or network isolation. KVM/Firecracker guest gates
remain BLOCKED, never promoted by unit tests. No benchmark was run; targets remain
unmeasured. No dependency vulnerability/security review or release audit is claimed.

## Later increment: execution deferred by user

Artifact verification, collector, rootfs helper and CLI integration were added
after the captured results above. New tests were authored but not executed.
No Go build, Go vet, Python execution, guest boot or infrastructure validation
was run in this increment. Formatting and Git whitespace checks are not tests.
A source-manifest record is in evidence/coding-increment.json. Rerun the complete
local suite and real-host gates before qualifying these changes.

## Runtime continuation

| Check | Result |
|---|---|
| `go build ./...` and `go vet ./...` | PASSED |
| TypeScript 5.7.3 build emitting JavaScript and declarations | PASSED |
| Python SDK and SPDX generator compilation, Bash syntax checks | PASSED |
| Debian amd64 package build and package metadata inspection | PASSED |
| CLI build reports `0.1.0-dev.1` | PASSED |
| Local archive, SPDX SBOM and build information checksum verification | PASSED |

The local `0.1.0-dev.1` archive was built from commit `1e783ea`. Runtime test
execution remains deferred, including PostgreSQL integration, real guest
boot, networking and backup recovery. The RPM builder was unavailable.
Package installation, signing and signed activation remain unverified.

## Local 0.1.0-dev.2 build

Observed 2026-11-27 UTC. The artifacts were built from
`92e94fdc7a31447e7d3f73470c7e9faf9d33a80b` with checksum-verified Go 1.27.4
on Linux amd64. The Go distribution archive had SHA-256
`7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840`.

| Check | Result |
|---|---|
| `go build ./...` and `go vet ./...` | PASSED with Go 1.27.4 |
| macOS arm64 CLI cross-build | PASSED. Output is a Mach-O arm64 executable. |
| TypeScript 5.7.3 type check, Python and JavaScript syntax checks | PASSED during source verification. These inputs are unchanged in the build revision. |
| `bash scripts/migrate.sh plan agent-runtime` | PASSED. Listed eight ordered migrations with SHA-256 digests. |
| Firecracker v1.18.0 release lock | PASSED. The upstream archive matched its published checksum and the two extracted binary digests were recorded. [Release lock](../configs/firecracker.lock.json) |
| Debian amd64 package | PASSED. Metadata reports `0.1.0~dev.2`. An independent build matched byte-for-byte. |
| Linux amd64 archive, SPDX SBOM and build information | PASSED. `sha256sum --check --strict SHA256SUMS` verified all three files. |
| Archive provenance and contents | PASSED. The archived Git revision matched the build revision. Five binary digests matched both the Debian package and SPDX inventory, eight migrations matched the Debian package, and the extracted CLI reported `0.1.0-dev.2`. |
| `bash scripts/reproduce.sh 0.1.0-dev.2` | PASSED. Separate Git checkouts under umasks `022` and `077` produced byte-identical archives, SBOMs, build information and manifests. Both manifests matched the working checkout build. |
| `govulncheck ./...` | PASSED. Scanner v1.10.0 with Go 1.27.4 and the Go vulnerability database updated 2026-11-24 15:56 UTC reported no vulnerabilities. |
| `npm audit --package-lock-only --ignore-scripts --json` | PASSED. npm 11.19.1 reported zero vulnerabilities in the TypeScript lockfile. |

The initial archive at `4677e78` reproduced between two checkouts using the same
umask, but its digest differed from the working checkout build because 81
archive entries inherited their checkout modes. The release script now exports
tracked source inputs from Git and fixes the permission mode on the appended
binaries.

### Artifact SHA-256 digests

```text
ed3c72f4f4bf641e7b319a1fdf027182aedd1cbadbf2975306bb104490c827b7  agent-runtime-0.1.0-dev.2-linux-amd64.tar.gz
4cef30c4cbd765c641c6436cb1bdce2a176d3737d0a491006ad921380ac1c4f7  agent-runtime-0.1.0-dev.2-linux-amd64.spdx.json
9af4d5bde43f69ad09e04de14664c69bee95e4d763ac6aab4e5fe02f8ad0dcfe  agent-runtime-0.1.0-dev.2-linux-amd64.buildinfo.txt
75c5014953c47ef2a125ddcc4aee80aa6626a363345fe64797c55cea94cea83c  agent-runtime_0.1.0~dev.2_amd64.deb
```

The artifacts are local and the archive manifest is unsigned. Runtime tests,
PostgreSQL migration application and multi-node recovery trials remain deferred.
KVM qualification remains blocked in the recorded environment. Package
installation and signed activation remain unverified. The RPM build is blocked
by the unavailable `rpmbuild`.

## Full audit and dev.3 verification

The audit baseline compiled and passed the existing suite before source
changes. The dev.3 verification then passed all 16 software gates, including
the simulated SDK and CLI workflow, PostgreSQL, and the archive, Debian and
RPM checks. The four host acceptance gates reported `BLOCKED_INFRASTRUCTURE`.
[Baseline](audits/INITIAL_IMPLEMENTATION_AUDIT.md) · [Final commands, results, and checksums](audits/FINAL_TEST_REPORT.md)

## Real KVM follow-up — 2026-11-29

The signed dev.3 qualification assets were exercised with root KVM access at
harness `7e1f96c`, using the release package declared from `926381b`. Host
preflight, actual Linux boot, VMM identities, seccomp and cgroup assignment were
observed. Both native lifecycle passes failed before authenticated readiness:
`resize2fs 1.47.0` received `EBUSY` on the mounted root device under the pinned
kernel's mounted-device write policy. The guest agent exited before vsock startup.

| Command | Observed result | Elapsed |
|---|---|---|
| Nonrouted `make verify-infrastructure` | FAILED; 0/2 lifecycle iterations | 192.872 s |
| Routed `make verify-infrastructure` with `--backups` | FAILED; 0/2 lifecycle iterations | 191.397 s |
| Separate persistent-guest setup after clearing failed allocations | FAILED; HTTP 409 PROVISIONING_FAILED | 62.402 s |

The independent diagnostic grew the Firecracker block device from 2 to 3 GiB,
but `df -B1 /` remained 774,307,840 bytes. Network listeners passed independent
client preflight; guest traffic decisions, persistence, checkpoints, supervisor
restart and backup restore were not reached. Multi-node recovery remains
`BLOCKED_INFRASTRUCTURE` without a second qualified node. Failed-create test
allocations were explicitly destroyed; all test VMMs and network resources were
removed and test services stopped. These failures do not change the earlier
software-suite results.

[Full findings and evidence](audits/KVM_QUALIFICATION_2026-11-29.md) ·
[Raw reports and redacted logs](evidence/kvm-20261129/README.md)

## Current verification and qualification — 2026-11-29

The latest two-host results supersede the blocked-infrastructure status above:
dev.5.2 single-node/routed qualification and two-node fenced recovery passed.
The final recovery retained direct-private-TLS, EC2 stop/describe observations,
off-host backup digest, restored machine identity, audit/metering reconciliation,
and cleanup status. The full report is
[fenced hosted recovery](audits/FENCED_RECOVERY_2026-11-29.md); its sanitized
measurements are in [evidence](audits/evidence/fenced-recovery-20261129/).

At source commit 3aaf47d, `make verify` passed all 16 software checks: format,
Go vet/build/race tests, Python tests and wheel install, TypeScript build,
simulated SDK/CLI workflow, PostgreSQL migrations/hosted tests, guest image
tooling, Go and npm security scans, archive/Debian/RPM release checks, and docs
contracts. The four infrastructure checks were correctly classified
`BLOCKED_INFRASTRUCTURE` because the workspace user cannot access /dev/kvm.
Separate dedicated-host results are recorded above and in the final KVM reports.

The source adds CLI streaming and binary file transfer to the simulated
developer workflow, checks rejection and cleanup for oversized CLI downloads,
and tests OTLP collector partial-success responses and route redaction. The
combined verification log and JSON report are in
`.artifacts/verification/all-r2lfw8d_`. Software verification does not replace
independent production security, licensing, or release-owner approval.

## Runstead rename verification — 2026-11-30

The Runstead rename introduces the new CLI, SDK, module, archive, and package
names. Existing service/data paths,
signature and credential domain strings, database migrations, image input
locks, and historical qualification evidence retain their original identities.
Go commands used the complete Go 1.27.4 toolchain in `/usr/local/go/bin`.

| Executed check | Observed result |
| --- | --- |
| `make test vet` | PASSED. Go race tests, all 14 Python tests, and Go vet. Includes Python legacy-import identity and credential fallback/precedence checks. |
| `go test -race -count=1 ./cmd/cli` | PASSED. Exercises requests with Runstead variables, legacy variables, and Runstead precedence when both are set. |
| `go test -race -count=1 -tags integration ./tests/integration -run '^TestSimulatedDeveloperWorkflow$' -v` | PASSED. Canonical Runstead imports and environment variables exercised lifecycle, streaming execution, binary file transfer, checkpoints, cleanup, and tenant isolation against the simulated backend. |
| `make build`, CLI version/help, and `cmp bin/runstead bin/agent-runtime` | PASSED. All binaries built; both CLI names have identical bytes and the help documents new variables and legacy aliases. |
| `python3 scripts/verify_source.py python-sdk` | PASSED. Built and installed the `runstead` wheel into a temporary target; both import names resolve to the same installed module and client class. |
| TypeScript `npm ci --ignore-scripts --no-audit` and `npm run build` | PASSED in a temporary source copy. Package and lockfile agree on `@runstead/client`; compiled entry point was present. |
| Source formatting, documentation contracts, and `git diff --check` | PASSED. Checked 59 Markdown files and 232 OpenAPI references, plus shell/Python syntax. |
| `python3 scripts/verify_release.py archive` | PASSED. Temporary-key signature verification, checksums, archive provenance, six binary SBOM entries, both Python import packages, Go notices, and independent reproduction under checkout umasks `022` and `077`. |
| `python3 scripts/verify_release.py deb` | PASSED. Built the `runstead` Debian package and verified both CLI names and retained service/migration paths. |
| `python3 scripts/verify_release.py rpm` | PASSED. Built the `runstead` RPM and verified both CLI names and retained service/migration paths. |

Release-check command logs are local under `.artifacts/runstead-rename/`.
Archive and package checks use temporary checkouts and test signing keys; they
do not publish a production release or install services. No new KVM host run,
production activation, or independent security review was performed for this
rename. The earlier dedicated-host reports remain the hardware evidence for
their exact pre-rename binaries. [Naming and migration](RENAMING.md)

## Current-source local KVM profile — 2026-11-30

The exact dev.6 host-agent artifact built from `1d00750` passed a fresh local
profile on the provisioned KVM host. Two concurrent guests passed all 41
lifecycle measurements; resource enforcement, process recovery, exact-artifact
qualification, and the two-guest benchmark smoke run passed. The negative
source-mismatch check failed closed as expected. Both test machines were
destroyed and no jail, receipt, or transient supervisor remained. The profile
was network-disabled and used a same-host replica; it does not qualify routed,
hosted, cross-zone, or hardened profiles. Raw, hashed evidence is in
[the current-source local-profile record](audits/evidence/dev6-local-20261130-1d00750/README.md).

## Review follow-up artifact qualification — 2026-12-01

Clean source `df5863c6a3d880648a505f3c2c150e0135b06403`, built with Go 1.27.4,
passed fresh local-profile qualification with the reused signed dev.4 guest.
All 41 lifecycle measurements passed with two concurrent guests, along with
resource enforcement, owned-process recovery, strict evaluation and a negative
wrong-source check. The two-guest benchmark smoke run passed with 1 MiB logical
transfers and backup/restore. All six machines were destroyed and the test
supervisor was stopped with no live jail or receipt remaining.

The adapted packaged host unit passed its doctor startup gate. A deliberate
20 GiB disk-budget configuration failed preflight with `MainPID=0`, confirming
that the runtime did not start. The successful isolated fixture used a 6 GiB
aggregate budget. The initial overlong-path/undersized-budget fixture failure
and its correction are retained with the successful results.

`python3 scripts/verify.py release` passed archive signing/reproduction and
Debian/RPM package checks from the same committed source. Packaging ran
concurrently with the guest checks on the same two-vCPU host, so timings remain
smoke observations. This is network-disabled local evidence with a same-host
replica; routed/hosted/hardened profiles, independent installation, production
signing ownership and concurrent/backlog performance acceptance remain open.
[Raw follow-up evidence, logs and checksums](audits/evidence/dev6-local-20261201-df5863c/README.md).

## Dev.7 completion and measured references — 2026-12-01

Clean source `7532ae8a6394458c92b430ed2ee399afa853e52b` passed all 25 software
checks, including race/fuzz/security scans, PostgreSQL restore/capacity, SDK
publication contents and signed/reproducible archive/Debian/RPM checks. The
separate exact-artifact local KVM run passed all 41 lifecycle measurements,
resource enforcement, owned-process recovery and strict qualification. Negative
wrong-source and systemd storage-gate checks passed. The host-agent SHA-256 is
`38944bbf1682b8366579852d71577fb86c8acc8eff0d9a67677648536d0f636a`.

The five-tenant/100-client HTTP/PostgreSQL fixture passed its explicit 250 ms
warmed local p95 reference budget while holding four relays and draining
100 dispatch jobs and 100 signed billing events. The cold phase and every raw
request remain separate. Ten 10,000-node refreshes and 10,001-node rejection
passed. Controlled node/billing fixtures do not establish VM or provider latency.

Thirty-six real-guest iterations with 8 MiB logical file payloads passed at
concurrency 1/2/4, including all predeclared reference budgets. Concurrency four
used 2:1 declared CPU overcommit on the two-CPU host. A separate two-guest
backup/restore smoke run also passed. Earlier checkpoint-order and overlapped
load failures are retained alongside the corrected successful runs.

All 42 successful-run machines were destroyed, with no live jail or process
receipt. The test supervisor was stopped and its unit removed; only disposable
destroyed-machine payloads were reclaimed. Networking was disabled and backups
used a same-host replica. These results leave independent guided acceptance,
production owner decisions/performance reproduction and other deployment
profiles open. [Raw evidence and checksums](audits/evidence/dev7-local-20261201-7532ae8/README.md) ·
[Engineering finding disposition](audits/DEV7_COMPLETION_2026-12-01.md).
