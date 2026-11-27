# Architecture decision records

1. Go standard library only for M0; no empty packages or speculative backend.
   Keep dependencies small until an actual runtime host is qualified.
2. Firecracker/KVM only. No Docker/QEMU-emulation fallback can satisfy VM gates.
3. Qualification is separate from provisioning. Doctor performs read-only checks
   plus a closed ephemeral empty KVM descriptor, never host configuration changes.
4. Proof requires an operator-started dedicated **jailed** VMM. No unjailed boot
   shortcut, seccomp disable switch or automatic firewall modification exists.
5. Filesystem persistence must work before advanced memory/device snapshots.
6. PostgreSQL is the intended metadata store; Redis is optional, not required for
   initial standalone operation. No durable-store implementation exists yet.
7. Module namespace/project name stay temporary. Brand research is separate.
8. No upstream release has been independently verified or selected. Previous
   draft references to v1.18.0 were unsupported and have been removed. Pin actual
   binary/image digests only after provenance/advisory verification; lack of a
   verified lock is a release blocker.

9. Local artifact integrity is separate from publisher authentication. Manifest
   acknowledgment is an operator assertion; no signature verifier is implemented.
10. User deferred test execution for the latest increment. New tests may be authored,
    but prior passing evidence must not be attributed to new or changed code.
