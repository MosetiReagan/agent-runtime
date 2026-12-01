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


## Publication constraint resolved

GitHub initially rejected publication of the active workflow SHA pins because
the OAuth token lacked `workflow` scope. The core change preserved the exact
patch and the prepared `hardening/dev6-workflow-pins` branch. The user subsequently
authorized the required scope through GitHub's device flow. The follow-up CI
change applies the reviewed immutable action references and resolves this
publication constraint; the original patch remains as a historical change record.

The first clean packaging attempt also found notices referring to test-only Go
modules. The inventory was corrected to modules actually linked into shipped
commands; the corrected candidate must pass fresh archive/reproducibility and
Debian/RPM verification before those results are closed.

The corrected candidate passed the complete clean software verifier and GitHub
Actions on `6c459ee`, including signing/reproducibility and Debian/RPM packaging.
The new runtime's two-guest KVM lifecycle run also passed live disk growth,
checkpoints, encrypted backup restore, tenant isolation, restart and cleanup.
A subsequent resource probe exposed a harness path-comparison error: after
Jailer's pivot_root, `/proc/PID/root` spelled `/` while its device/inode matched
the assigned jail directory. The probe now compares kernel directory identity
and retains that identity and the harness hash. The failed probe/diagnostic are
retained separately; completed lifecycle evidence remains tied to the unchanged
`6c459ee` runtime bytes. Remaining resource/recovery/benchmark stages use the
corrected probe and must retain their own results before a profile verdict.


## Final measured outcome

The resumed resource and process-recovery probes passed against the unchanged
`6c459ee` runtime. Local-profile assembly/evaluation returned `QUALIFIED`, and a
mismatched-source negative check failed as expected. The two-guest benchmark
smoke run passed. All eight test machines ended DESTROYED, with zero live guests,
receipts or owned jails; the transient supervisor was stopped. The credential-
scanned [raw evidence](evidence/dev6-local-20261130/README.md) records the exact
runtime/guest hashes, probe correction and all scope limitations. These results
do not qualify rebuilt current-head binaries or any routed/hosted/hardened profile.

PR #2 merged the implementation history into the default branch. The follow-up
CI change applies the prepared workflow SHA pins after the required authorization.
At that stage, independent security/licensing review,
independent install/recovery adoption, representative performance reproduction
and promotion of hardening candidates remain external acceptance gates.

## Current-source local-profile rerun

On November 30, 2026, the dedicated local KVM workspace ran the same local
profile against a newly built host-agent artifact from source commit `1d00750`.
All lifecycle, resource, recovery, strict-evidence, and two-guest benchmark-smoke
checks passed. The source and runtime digest, signed guest inputs, cleanup state,
and raw JSON measurements are recorded in
[the current-source evidence](evidence/dev6-local-20261130-1d00750/README.md).
The profile had networking disabled and used a same-host replica. Routed and
hosted profile qualification was not part of this run.

## Second independent review received

On December 1, 2026, the project owner supplied the
[second independent review](SECOND_INDEPENDENT_REVIEW_DEV6.md) of `afacbe6`.
It reports all prior Critical/High findings fixed, no new exploitable security
finding and no Critical/High licensing findings. Installation startup/preflight,
stream admission fairness, configurable capacity, performance acceptance,
signing procedures and licensing metadata remain open remediation. The later
local-profile runs above address the report's missing-dev.6-local-evidence
concern for their exact artifacts; other profiles and rebuilt artifacts still
need their own evidence.
