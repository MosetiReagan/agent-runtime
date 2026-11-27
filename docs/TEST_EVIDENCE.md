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
