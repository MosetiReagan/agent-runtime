# Release readiness report

**Ready for dedicated-node qualification. Production release is blocked.**
The local `0.1.0-dev.3` archive and packages were built and verified from
`926381b`. The software tests verify the boundaries they exercised. A
production security or isolation claim requires the qualified-host checks.
[Final test report](FINAL_TEST_REPORT.md)

| Gate | Status |
|---|---|
| Local lifecycle, API, SDK and CLI software workflow | PASSED with the development/test backend |
| PostgreSQL schema, hosted authorization and placement | PASSED with temporary PostgreSQL and simulated nodes |
| Debian, RPM, archive checksums and reproduction | PASSED |
| Signature, altered manifest and rollback | PASSED with temporary signing materials and a scratch installation |
| Kernel, Firecracker, Jailer, rootfs, cgroup and vsock acceptance | BLOCKED_INFRASTRUCTURE |
| Guest egress, port publication, resource enforcement and leak inspection | BLOCKED_INFRASTRUCTURE |
| Real multi-node recovery, fencing and replica restore | BLOCKED_INFRASTRUCTURE |
| Independent image supply chain, licensing, review and production signing | OPEN |

Current check results and all known unverified paths are recorded separately.
[Final feature matrix](FINAL_FEATURE_COMPLETENESS_MATRIX.md) · [Known limitations](FINAL_KNOWN_LIMITATIONS.md)

Transfer the repository bundle and checksums, prepare the reviewed guest
artifacts on a dedicated node, and run the opted-in infrastructure targets.
[Exact transfer and qualification procedure](NEXT_INFRASTRUCTURE_TEST_PLAN.md)
