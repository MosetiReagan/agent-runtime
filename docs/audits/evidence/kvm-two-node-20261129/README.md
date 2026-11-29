# Two-node qualification evidence

The [original report](../../KVM_TWO_NODE_2026-11-29.md) records the state of
the 09:00 UTC run. The later external fence and same-machine recovery passed
in the [final recovery report](../../FENCED_RECOVERY_2026-11-29.md).

- `node2-nonrouted/` and `node2-routed/` contain complete reports, measurements,
  launch observations, cleanup and journals from the new host.
- `node2-ingress/` proves published source allow/deny and immediate guest-flow
  cleanup. `routed-fixture-*` records operator fixture setup and removal.
- `hosted/results.json` records the final hosted/transfer gates. `jobs.json`,
  `audit.json`, `usage-records.json`, `usage-api.json` and `billing-outbox.json`
  preserve queue, metering and audit evidence. Enrollments ended disabled.
- `hosted/results.first-attempt.json`, `hosted/first-attempt.log` and
  `hosted/first-attempt-operations.json` retain the collector's premature read
  during a queued restart. The operation succeeded and markers remained intact.
  The resumed collector waits for the specific new operation to succeed.
- `harness/` retains the first and resumed ad hoc hosted collectors. These use
  root-only local test credentials; they are evidence, not a general installer.
- `node2-install-attempt.log` retains an operator installer error: it omitted
  creating `/etc/agent-runtime` on a fresh host. Configuration resumed after
  verifying the installed package and retaining the generated credentials.
- `fencing-preflight.json` records denied EC2 dry runs during the initial run.
  `transport-scope.json` records that run's direct-port timeout and TLS-over-SSH
  scope. Both are superseded by the final recovery report for current status.
- `node*-final-cleanup.json`, `node*-posttest-provenance.json` and
  `final-control-cleanup.json` record destroyed guests, stopped services,
  restored original host/API configurations, unchanged signed artifacts and
  removal of the temporary database listener and SSH forwarding.
- Test archives were deleted after recording their sizes and hashes in
  `node*-test-backup-cleanup.json`.

Public/private host addresses and AWS account/instance identifiers are redacted
in these exports. Guest fixture addresses remain to explain packet rules.
`evidence-provenance.json` maps raw file hashes to the initial redacted export;
`transport-scope.json` and this index were added after that export.
Two exported logs have trailing whitespace/final empty lines normalized; their
raw source copies remain intact and the export provenance records this change.
`SHA256SUMS` covers the final exports and does not authenticate their origin.
The exact-secret scan checked API/node/database test credentials and the shared
backup key; private keys and raw credentials remain outside the repository.
Raw evidence remains under `/home/ubuntu/kvm-two-node/evidence` on the
workspace host; the second host retains its own qualification reports.
