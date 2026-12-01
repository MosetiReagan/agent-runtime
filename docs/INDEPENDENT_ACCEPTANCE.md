# Independent operator acceptance

This is an optional procedure and evidence form for independent deployment
assurance. It is not a prerequisite for publishing a community source or binary
release. Operators seeking production or hosted-service assurances can use it
to validate their intended deployment. The supplied
[second independent review](audits/SECOND_INDEPENDENT_REVIEW_DEV6.md) records
security/licensing and operational findings for `afacbe6`; it does not record a
successful guided installation. Use an operator who did not author the implementation.
Record operator/reviewer,
start/end times, source commit, signed package/guest hashes, selected profile,
host hardware/kernel/systemd, every command result and deviations. Keep secrets
and customer data out of the retained public evidence.

1. Clone the default branch on a fresh development machine; confirm the documented
   version and release evidence describe that tree. Build and run all software
   checks from a clean revision. Attempt strict qualification with missing,
   malformed, stale and wrong-artifact evidence; all must fail.
2. On an approved fresh KVM host, independently follow installation and signed
   artifact verification. Record every undocumented prerequisite or correction.
   Use a separate tenant and approved allow/deny network fixtures. Run the chosen
   profile, retain raw results and assemble/evaluate its exact-artifact report.
3. Use Python, TypeScript and CLI to create, execute/stream/cancel, transfer binary
   data, paginate, restart, expand storage, checkpoint and restore. Confirm the
   other tenant cannot access the machine, files or operations. Inspect disk
   requested/confirmed/reserved values and reconciliation states.
4. Interrupt test operations at the documented failure boundaries. Verify that
   unknown resize outcomes retain capacity, node coordination remains available
   under public invalid-token pressure, and cleanup preserves unrelated processes
   and network objects. Use only the dedicated harness-owned VMM for signals.
5. Rotate tenant, node, administrator, publisher and backup credentials using the
   runbooks. Confirm old credentials fail with the documented in-flight limits;
   node enabled state, endpoint, capacity and fencing must not silently change.
6. Perform a timed database recovery from the actual encrypted off-host store into
   an isolated destination with representative data. Reapply post-backup revocations,
   reconcile nodes/reservations and check billing receiver deduplication before
   activating. Compare measured RPO/RTO with the approved objectives.
7. Exercise signed activation and compatible rollback. Re-run profile checks on
   the selected binary/guest pair. Do not reuse the old build's qualification.
8. Reproduce the published benchmark configuration and raw measurements, including
   errors and cleanup. Distinguish API latency, guest work and logical file transfer
   from physical storage limits. Record unexplained variation.
9. Have a separate security/licensing reviewer assess the boundary, dependency,
   guest/kernel redistribution and operational evidence. Record unresolved findings,
   owner and release decision. Review on the intended hardware/kernel profile.

Claiming independent acceptance requires a retained completed record, not checkmarks added by the
implementation author. File a documentation or code correction for each failure
and rerun affected checks on the corrected revision. The supplied independent
review is recorded with its historical findings and later engineering dispositions.
Successful independent acceptance is claimed only when the operator supplies
that record; its absence does not block community publication.
