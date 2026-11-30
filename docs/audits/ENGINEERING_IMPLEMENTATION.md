# Engineering roadmap implementation

This work continues the November 30, 2026 review of `9f7c5cd`. Historical
qualification evidence and published tags remain immutable. New software
verification is not evidence that newly built binaries passed KVM qualification.

## Work sequence

1. Implemented: explicit software, boot, and profile qualification verdicts;
   strict artifact and freshness checks; regression tests.
2. Implemented: bounded HTTP admission, pooled PostgreSQL access, typed errors,
   cancellation, metrics, and immediate credential revocation.
3. Implemented: forward-only disk-resize accounting and reconciliation tests.
4. Implemented and exercised: database restore drill, recovery and rotation runbooks.
5. Implemented: immutable supply-chain inputs, credential handling, workload profiles,
   parser fuzzing, SDK behavioral contracts, and script repairs.
6. Implemented: benchmark and independent-operator procedures, version policy and
   release documentation. Final verification, dedicated-host measurements and
   GitHub publication are tracked in the execution evidence below.

## Evidence policy

Record executed checks, exact revisions and artifact hashes, failures, and external
constraints with the candidate. Independent review and adoption require
other people; do not claim they occurred merely because a procedure exists.

## Execution evidence

Pre-commit unit/race/vet/build checks, Python contracts, the TypeScript behavioral
suite, Python/TypeScript/CLI software workflows, PostgreSQL migrations/hosted
contracts and the isolated restore drill passed. The restore drill compared all
table contents, verified authorization/fencing/outbox state, rejected tampering
and protected nonempty targets. Fuzz smoke tests and dependency scans passed in
their recorded runs. Logs and structured reports are retained in
`.artifacts/engineering` and `.artifacts/verification`; final clean-source release
and hardware results must name the exact candidate revision and artifact hashes.

GitHub private vulnerability reporting was enabled and its enabled state read
back on November 30, 2026. No independent review or adoption is implied.

The restricted guest unit and proposed host capability/device bounds are
explicitly unqualified candidates. They are not installed as live defaults.
Promote them only after the documented real lifecycle/network/resize measurements.
