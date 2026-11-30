# Final test report

The latest dedicated-host results are the
[dev.5.2 KVM qualification](KVM_QUALIFICATION_DEV5_2026-11-29.md),
[two-node workflow](KVM_TWO_NODE_2026-11-29.md), and
[fenced recovery](FENCED_RECOVERY_2026-11-29.md). The actual EC2 source-stop
gate, direct private TLS path, same-machine-ID recovery, and off-host restore
all passed. The earlier software and dev.4 results below remain historical
records.

The current source also extends the simulated developer workflow to verify CLI
streaming and binary file upload/download. The OTLP exporter now reports partial
collector rejections, with response and route-redaction tests.

At source revision `3aaf47d`, `make verify` passed all 16 software checks.
Four infrastructure gates reported `BLOCKED_INFRASTRUCTURE` because the
workspace user cannot access /dev/kvm; qualified-host results are reported in
the linked KVM runs. The structured report and logs are retained in
`.artifacts/verification/all-r2lfw8d_`.

The combined verification run on 2026-11-27 used Go 1.27.4, Python 3.12,
Node.js 24, PostgreSQL 16.15, and RPM 4.18.2. It ran from clean revision
`926381bc1370c58c4e146ff7c71833f9a4f3451a`. The result was **16 passed,
zero failed, and four BLOCKED_INFRASTRUCTURE**. Individual logs and
`report.json` are in `.artifacts/verification/all-ut3v1nmv`.
[Verification commands](../VERIFYING.md)

| Check | Result |
|---|---|
| Go formatting, compilation, and vet | PASSED |
| Race-enabled Go tests | PASSED. 37 top-level tests and 58 passing test events including subtests. |
| Python unit suite and installed wheel | PASSED. 12 tests and import of the installed wheel in a temporary target. |
| TypeScript | PASSED. Built from the locked TypeScript dependency. |
| SDK and compiled CLI workflow | PASSED. Actual API and guest handlers, private Unix sockets and a simulated backend. |
| PostgreSQL migrations and hosted API | PASSED. Applied and reapplied nine migrations, rejected an altered checksum, and verified roles, quotas, multi-node placement, leases, metering, fenced reassignment and node metadata. |
| Guest image builder | PASSED. Base, Python, and Node profiles produced and passed read-only ext4 checks in scratch fixtures. |
| Dependency scans | PASSED. `govulncheck` found no vulnerabilities and npm audit reported zero in the locked dependency set. |
| Archive, Debian, and RPM | PASSED. Archive reproducibility, temporary-key signature, SPDX hashes, license notices, and both package formats. |
| Markdown links, OpenAPI references, Bash and Python syntax | PASSED. The combined run validated 43 Markdown files and 232 OpenAPI references before the final reports were added. |

The PostgreSQL runner stopped its test instance and the SDK fixture verified
that the created machines were destroyed and their test workspace directories
removed. The production Firecracker request generator used a controlled HTTP
double. Process-receipt and pidfd tests used an owned child process.
[Initial baseline](INITIAL_IMPLEMENTATION_AUDIT.md)

A separate activation test at `4b6424a` signed two local fixture builds,
activated both in a disposable protected prefix, rejected a changed manifest
without changing the active binary, and rolled back to the first build.
The upgrade code is identical between that test and `926381b`. An intermediate
archive verification failed because the notice test assumed a specific
copyright spelling. The final run compares the actual Go license and patent
files and passed.

## Qualification guest builds

`make verify` at `b1bbd94` passed all 16 software checks, with zero failures
and four `BLOCKED_INFRASTRUCTURE` checks. The log and structured report are
in `.artifacts/verification/all-fyvnbp7i`. The signed release archive check
confirmed the pinned guest recipe was included. The image fixture verified
ACL entries and the exact bytes of the other extended attributes.

Two full builds used e2fsprogs 1.47.0, separate staging directories, and the
same temporary Ed25519 key. Both passed `e2fsck -f -n` and every file in the
signed bundle matched across the builds. The builder checked the Ubuntu
signature, 267 package versions and copyright hashes, the signed kernel
and matching source RPM, and all three Ubuntu extended attributes. The
runtime verifier checked the staged files and authenticated the deployment
manifest. `debugfs` confirmed the dev.3 guest binary and enabled systemd
unit inside the disk. The archived binary matched the one in the Debian
package. [Build and verification procedure](../deployment/QUALIFICATION_GUEST.md)

The transfer archive contains the public test key. Its private key was
deleted after reproduction. The archive and checksum are staged under
`.artifacts/transfer`. A separate extraction verified all 24 payload file
checksums. Both bundled executables reported version `v1.18.0`.

```text
e2468621a02af2f49979628ff907b2e02097b8dd435f8a3dfbf6eab978edf3f8  agent-runtime-qualification-noble-20261124.tar.zst
b0a5eac2554a0b2d2e1cd7ec78a91bfb1b3f1f1fb2b1dd2500dff41e118bde41  rootfs.ext4
bd8327904d74bb95d02ba2e5ad4a3f4e791a58ec64fb377615e87f645cf82afa  kernel
8cf3e26025fa6969cd02cef85d407eec6dc5576271df4fae004587a4ba69732b  artifacts.json
56796e330aae485f6139255ad1015fb05065d9f21fad564b6b7ccae9ad554af2  publisher.pem (DER public key fingerprint)
```

## Host acceptance

| Case | Result |
|---|---|
| Firecracker, Jailer, real guest boot and lifecycle | BLOCKED_INFRASTRUCTURE |
| Actual guest network enforcement | BLOCKED_INFRASTRUCTURE |
| Kernel cgroup and VMM identity enforcement | BLOCKED_INFRASTRUCTURE |
| Owned VMM termination and real disk recovery | BLOCKED_INFRASTRUCTURE |

The current identity lacks access to `/dev/kvm`. Separate matrix rows cover
additional deployment boundaries, including hosted operation with multiple
real nodes. [Qualified-host procedure](NEXT_INFRASTRUCTURE_TEST_PLAN.md)

## Local dev.3 artifacts

The bundle has SHA-256 checksums but no release signature. The artifact
verification suite used a temporary key in its scratch directory.
The archived build revision matched the tested Git commit. All five binary
digests matched the binaries in the Debian and RPM packages.

```text
e918eed5aafa8d6f06d827009ceb3486cc36c1c42add15708a1aca7a0bc33693  agent-runtime-0.1.0-dev.3-linux-amd64.tar.gz
5227ba8fc46c14db89b238abb17c7c756dd4e75766ad318174f74af8ed970a83  agent-runtime-0.1.0-dev.3-linux-amd64.spdx.json
9af4d5bde43f69ad09e04de14664c69bee95e4d763ac6aab4e5fe02f8ad0dcfe  agent-runtime-0.1.0-dev.3-linux-amd64.buildinfo.txt
ade0b7bf323698c88fc918a0934131d0a024a21cb4420f0eacb91f115dcbf3cd  agent-runtime_0.1.0~dev.3_amd64.deb
83ebc3363087c3704c2c54343666aa29dbc9bafcc8810be2eaff60beb9a37835  agent-runtime-0.1.0-0.dev.3.x86_64.rpm
```

## Dev.4 retest candidate

The real dev.3 KVM run observed Linux boot. The guest agent received `EBUSY`
from `resize2fs` before starting vsock. Dev.4 queries the root block device
read-only and asks the mounted filesystem to grow with `EXT4_IOC_RESIZE_FS`.
The pinned kernel and its mounted-device write policy are preserved.
[Real KVM findings](KVM_QUALIFICATION_2026-11-29.md)

The dev.4 package and embedded guest binary were built from `e6bdcdc`.
The exact packaged guest binary was invoked inside a disposable copy of the
signed root disk mounted on a loop device in a private mount namespace.
Linux 6.18.0 grew the ext4 data capacity from 774,307,840 to 2,094,637,056
and then 3,151,536,128 bytes after the backing disk expanded to 2 and 3 GiB.
Reapplying each resize kept the reported size stable. `e2fsck -f -n` passed.

`make verify` at `741c6aa` produced 16 `PASSED` checks and four
`BLOCKED_INFRASTRUCTURE` checks on the development VM. The integration fixture
confirmed that failed create replay returns the same machine ID, another
tenant receives 404, and the harness removes the failed allocation. Two signed
guest builds matched byte-for-byte and the embedded executable matched the
Debian package. Real dev.4 Firecracker qualification is `NOT_RUN`.
[KVM retest plan](NEXT_INFRASTRUCTURE_TEST_PLAN.md)

```text
85a1c683fe847e19fd81fd250525e92cfbba1d7ad88715fc48c3ffd4dedadddb  agent-runtime_0.1.0~dev.4_amd64.deb
11f42e2f947512ea9a26b252036bfaa55d0ef6c115dbedffe369bddfe1deeaf9  agent-runtime-qualification-noble-20261124-dev.4.tar.zst
00f2a4033fe0a519b63fd68346f9ffaa40149c439a64f15a25ffcb3b84bf29bd  rootfs.ext4
```
