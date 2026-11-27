# Initial implementation audit

The audit examined the 183 tracked paths at `add16b3` across the five entry points, Go packages, migrations 001–008, OpenAPI, both SDKs, shell/Python tooling, package definitions, service units, configuration examples, tests and project documentation. It followed local requests from the Unix gateway through the supervisor and durable engine, and hosted requests from tenant authentication through PostgreSQL placement, leasing and node reporting. [Feature matrix](FEATURE_COMPLETENESS_MATRIX.md)

## Baseline evidence

| Command or check | Result |
|---|---|
| `make build` with Go 1.27.4 | PASSED |
| `make vet` with Go 1.27.4 | PASSED |
| `make test` with Go 1.27.4 | PASSED. Go race suite, 22 Go test functions including subtests, and seven Python tests. |
| `gofmt -l` over tracked Go files | PASSED. No output. |
| `bash scripts/migrate.sh apply agent-runtime` | PASSED against a private, temporary PostgreSQL 16.15 instance. Versions 1–8 present. |
| Real Firecracker, Jailer, resource and networking acceptance | BLOCKED_INFRASTRUCTURE. Carries forward the recorded KVM limitation. |

Baseline command logs are in `/tmp/runtime-audit-baseline.2kAUNH`. The database process was stopped after the migration check. [Recorded host evidence](../evidence/firecracker-preflight.json)

## Existing functionality and found gaps

- The lifecycle architecture is connected to a real Firecracker backend. Create reserves metadata, Start stages artifacts, and the backend calls the Jailer and waits for authenticated guest readiness. The operation journal has replay tests. Initial create replay can treat a recorded provisioning failure as success. Failed cleanup can fall outside the periodic recovery path. Configuration request generation has no isolated test entry point.
- The host agent reaches an unprivileged gateway over Unix sockets and can report to a separate hosted control plane. Local key mappings accept duplicate digests. Hosted placement and leases are implemented in SQL, but the baseline had no PostgreSQL tests. Administrative mutations generally omit the SQL audit trail.
- Guest command, bounded streaming, cancel and descriptor-relative file handlers have executable production paths. The available token-rotation tests cover just the protocol credential calculation. The existing fake backend is confined to runtime journal tests. There is no production mock backend and no simulated SDK workflow test.
- A persisted root disk serves both persistence settings. Checkpoint create, integrity and restore run through storage code, and authenticated backup archives can be replicated and restored. Checkpoint deletion and storage corruption tests are absent.
- Networking builds testable plans and persists leases before kernel operations. Port publication has source tests. Running a routed, default-deny guest and observing host/TAP/nftables and cgroup behavior remain hardware or privilege gates.
- The REST services use request IDs and bearer authorization. Local error formatting and validation are inconsistent. Machine inventories are unbounded. Several hosted administrative endpoints are absent from OpenAPI, and the older error guide claims no HTTP registry. Remote CLI and SDK end-to-end behavior is untested.
- Packaging has Debian and RPM recipes, signed activation code, locked Firecracker inputs, documented installation, and reproducible dev.2 archive evidence. RPM execution was unverified at this checkpoint. The guest image builder prepares the M0 diagnostic tree and has no runtime guest preparation mode. The module path and example deployment values are deliberately branded/configuration placeholders.
- The biggest assurance gaps are local API and guest execution tests, independent Firecracker API and process fixtures, checkpoint/backup tests, repeatable database tests and integration, documentation checks, CI, and combined release verification. The current hardware collector has stale `NOT_IMPLEMENTED` values for checks that require infrastructure.

Initial tally is 8 verified and 64 implemented but unverified capabilities, 19 partial, 14 missing, and 7 separate infrastructure gates across 112 rows.
