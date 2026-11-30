# Verify the software

Run as an unprivileged user from a clean Git checkout with Go 1.27.4, Python
3.11 or later and pip, Node.js 24 and npm, PostgreSQL 16 or later server and
client tools, e2fsprogs, Debian and RPM packaging tools, and GnuPG. Clean Git
sources make the release check reproducible. The same software checks run in CI.

```sh
go install golang.org/x/vuln/cmd/govulncheck@v1.10.0
export PATH="$(go env GOPATH)/bin:$PATH"
make verify
```

| Target | Coverage |
|---|---|
| `make verify-unit` | Formatting, Go build and vet, race-enabled unit tests, Python tests and wheel installation, TypeScript build and behavioral contracts |
| `make verify-integration` | Python and CLI over a private Unix socket, a fresh PostgreSQL database, a separate restore drill, TypeScript fetch workflow, and ext4 guest image construction |
| `make verify-security` | Go vulnerability/npm scans and parser fuzz smoke tests |
| `make verify-release` | Clean-checkout signing and reproduction, bundle and SBOM checks, Debian and RPM metadata |
| `make verify-infrastructure` | Host capability check and opted-in qualification workload |

The combined run also checks Markdown links, OpenAPI references, and Bash and
Python syntax. Results and command logs are written under
`.artifacts/verification`. `PASSED` and `FAILED` describe executed checks.
`BLOCKED` identifies missing software prerequisites. Missing KVM is recorded
as `BLOCKED_INFRASTRUCTURE`. `NOT_RUN` records unexecuted checks. Failed or
blocked software checks exit nonzero.

The development/test backend compiles only into the Go integration test.
It uses a directory as the guest workspace and a private Unix socket for
the guest HTTP protocol. Test commands use a fixed allowlist. The test reaches
the production API, metadata, guest handlers, and checkpoint implementation.
Its simulated disk and local shell supply software coverage. Firecracker, TAP,
nftables, and isolation need separate infrastructure qualification.

The database test starts a fresh instance on a private Unix socket, applies
migrations twice, checks that altered applied migrations are rejected, runs
the hosted suite, and stops the instance. Wheel installation and release signing
use temporary targets and keys.


The verdict names distinguish `SOFTWARE_VERIFIED`, narrow boot/transport proof,
and `QUALIFIED` profile evidence. Require a fresh exact-artifact report with
`RUNTIME_VERIFY_REQUIRE_INFRA=1`; absence or malformed evidence is nonzero.
[Qualification schema and commands](QUALIFICATION.md)

The security target fuzzes manifest, signed capability, bootstrap, execution
frame, path and UTF-8 boundary decoders. Shared stream fixtures under
`sdk/contracts` run through Python, TypeScript and the CLI. The TypeScript tests
also bound JSON/error/download handling and exercise safe read retries,
pagination and cancellation. The test-only integration backend covers SDK
behavior, not a VM isolation or hardware performance claim.
