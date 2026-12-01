# Release readiness report

Historical dev.3 snapshot. For current dev.6 qualification and the supplied
second independent review, see [current release readiness](../RELEASE_READINESS.md).
The statuses below retain their original revision and scope.

**Ready for dedicated-node qualification. Production release is blocked.**
The local `0.1.0-dev.3` archive and packages were built and verified from
`926381b`. The pinned test guest includes that build's guest agent, the kernel,
Firecracker and Jailer, and a manifest signed with an ephemeral test key.
[Final test report](FINAL_TEST_REPORT.md)

| Gate | Status |
|---|---|
| Local lifecycle, API, SDK and CLI software workflow | PASSED with the development/test backend |
| PostgreSQL schema, hosted authorization and placement | PASSED with temporary PostgreSQL and simulated nodes |
| Debian, RPM, archive checksums and reproduction | PASSED |
| Signature, altered manifest and rollback | PASSED with temporary signing materials and a scratch installation |
| Pinned guest vendor inputs, license inventory, ext4 reproduction and test manifest | PASSED on the development server |
| Kernel, Firecracker, Jailer, rootfs, cgroup and vsock acceptance | BLOCKED_INFRASTRUCTURE |
| Guest egress, port publication, resource enforcement and leak inspection | BLOCKED_INFRASTRUCTURE |
| Real multi-node recovery, fencing and replica restore | BLOCKED_INFRASTRUCTURE |
| Independent security, redistribution review and production signing | OPEN |

Current check results and all known unverified paths are recorded separately.
[Final feature matrix](FINAL_FEATURE_COMPLETENESS_MATRIX.md) · [Known limitations](FINAL_KNOWN_LIMITATIONS.md)

Transfer the repository bundle, Debian package, test guest, and checksums to
a dedicated node. Install the test artifacts and run the opted-in
infrastructure targets.
[Exact transfer and qualification procedure](NEXT_INFRASTRUCTURE_TEST_PLAN.md)
