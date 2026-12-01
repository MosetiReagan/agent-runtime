# Verify the software

Run verification as an unprivileged user from a clean Git checkout. The module declares Go 1.25.0; use Go 1.25 or later. The full suite also needs Python 3.10 or later, Node.js and npm, PostgreSQL 16 or later with server and client tools (including initdb, pg_ctl, and psql), e2fsprogs, Debian and RPM packaging tools, GnuPG, and OpenSSL. The security checks use govulncheck.

For core tests and static analysis:

    make test vet

For the complete software verification suite:

    go install golang.org/x/vuln/cmd/govulncheck@v1.10.0
    export PATH="$(go env GOPATH)/bin:$PATH"
    make verify

| Target | Coverage |
| --- | --- |
| make verify-unit | Formatting, Go build and vet, race-enabled Go tests, Python tests and wheel installation, TypeScript build and behavioral contracts |
| make verify-integration | CLI and SDK workflow, PostgreSQL migrations and restore drill, TypeScript fetch workflow, and guest image tooling |
| make verify-security | Go vulnerability and npm scans plus parser fuzz smoke tests |
| make verify-release | Archive, Debian and RPM package checks, signing and reproducibility checks, and software bill of materials |
| make verify-infrastructure | Host capability checks and the explicitly opted-in qualification workload |

The full run also checks Markdown links, OpenAPI references, and Bash and Python syntax. Reports and command logs are written under .artifacts/verification. A passing software suite does not qualify Firecracker, KVM isolation, or a deployment profile.

The development backend used by integration tests simulates guest work in a temporary workspace. It exercises production API, metadata, guest-handler, and checkpoint paths, but it does not run a Firecracker guest. Hardware qualification is a separate operator-run process described in [qualification](QUALIFICATION.md) and [hardware requirements](deployment/HARDWARE_REQUIREMENTS.md).

The verifier reports missing prerequisites as blocked checks and keeps infrastructure outcomes separate from software results. Review each report before making claims about a release or deployment.
