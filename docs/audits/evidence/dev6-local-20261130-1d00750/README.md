# Runstead dev.6 local-profile qualification — November 30, 2026

This run qualifies the exact Runstead host-agent artifact built from source
commit `1d0075089d0bf34664d20a6de904471c6c554225` with Go 1.27.4. The runtime
SHA-256 is recorded in [subject.json](subject.json). Guest, kernel, Firecracker,
and Jailer identities are recorded there as well. The signed dev.4 guest inputs
were reused; this run does not qualify a new guest image.

## Results

- The 41 real-guest lifecycle measurements passed with two concurrent guests.
  They covered create, guest readiness, execution, tenant isolation, file
  transfer, persistence, live disk growth, checkpoints, encrypted backup and
  restore, restart, and destruction.
- Resource-enforcement and owned-process recovery probes both passed. The
  profile assembler and strict evaluator returned `QUALIFIED` for this exact
  local artifact.
- A negative evaluator check paired the evidence with the prior `main` commit
  and correctly rejected the source mismatch.
- The two-guest, two-iteration benchmark smoke run passed with a 1 MiB logical
  transfer payload. This is a smoke test, not statistical performance or density
  qualification.
- After the run, both machines created by this evidence set were `DESTROYED`;
  there were no live jail directories, receipts, or running transient supervisor.
  [Cleanup record](final-cleanup.json)

## Scope

This was the local profile with guest networking disabled and a same-host test
backup replica. The configured routed allow/deny endpoints did not respond from
this host, so this run contains no routed-network result. It adds no hosted,
two-node, cross-zone, restricted-guest, or production-availability evidence.
Those claims remain bound to their own existing artifacts and reports.

Raw measurement files, exact artifact identities, evaluator outputs, command
exit codes and timings are retained in this directory. `SHA256SUMS` covers the
JSON evidence files.
