# Software, transport and release qualification

`make verify` checks software and packaging. A zero exit code is accompanied by
`SOFTWARE_VERIFIED`; unavailable KVM checks remain visible. It is not a release
qualification verdict. `make qualify-boot PROOF_ARGS='...'` is an operator-started
VMM transport diagnostic. Success means `BOOT_AND_TRANSPORT_VERIFIED`; it leaves
jailer enforcement, networking and operator cleanup explicitly outside its
verdict. `--jail-root` binds its staged kernel/rootfs hashes to the actual
`/kernel` and `/rootfs.ext4` paths used by that diagnostic.

## Profile gates

| Profile | Required checks |
|---|---|
| `local` | Lifecycle/persistent data/checkpoint restore; jail UID/GID, seccomp and assigned chroot; kernel cgroup limits; process-failure recovery; cleanup |
| `routed` | Local gates plus controlled allow/deny networking and namespace/TAP/route/nftables/conntrack/lease cleanup |
| `hosted` | Routed gates plus tenant isolation, encrypted backup restore and externally fenced same-machine recovery |

A local result makes no networking or hosted-availability claim. The host
qualification script now inspects the live VMM's executable and chroot, not just
an operator-supplied executable path. The runtime's authenticated version response
reports its running executable SHA-256, exact source commit and dirty-source flag.
Build with `scripts/build.sh` from a committed clean tree to populate that identity.

Each profile report identifies `schema_version`, `profile`, `observed_at`,
`subject`, host kernel/architecture/profile, Firecracker/Jailer version strings,
and named checks with status and evidence references. `subject` is exactly:

```json
{
  "source_commit": "FULL_LOWERCASE_GIT_OBJECT_ID",
  "artifacts": {
    "runtime": "SHA256_OF_RUNNING_HOST_AGENT",
    "guest_kernel": "SHA256_OF_VERIFIED_TEMPLATE_KERNEL",
    "guest_rootfs": "SHA256_OF_PRISTINE_VERIFIED_TEMPLATE_ROOTFS",
    "firecracker": "SHA256_OF_EXECUTED_VMM",
    "jailer": "SHA256_OF_VERIFIED_JAILER"
  }
}
```

The uppercase labels are explanatory placeholders; real inputs require full
lowercase hex digests. Approve this expected manifest independently from the
evidence producer. The evaluator rejects mismatched commits/hashes, missing or
failed gates, duplicate JSON keys/checks, missing host/tool identity, stale inputs
(24 hours by default), naive timestamps and excessive future clock skew. It
cannot authenticate a fabricated operator report; use protected CI artifacts or
an authenticated operator channel. Preserve raw logs and signed input manifests.

## Collect and evaluate

On the authorized dedicated host, run the workload and resource/recovery probes
from [the host plan](audits/NEXT_INFRASTRUCTURE_TEST_PLAN.md), retaining
`qualified-runtime.json`, `resources.json` and `recovery.json`. Select the approved
template and signed host configuration. `make verify-infrastructure` writes the
host-probe JSON alongside its structured report.

```sh
python3 scripts/assemble_qualification.py --profile local \
  --runtime /evidence/qualified-runtime.json --resources /evidence/resources.json \
  --recovery /evidence/recovery.json --node-config /etc/agent-runtime/host.json \
  --cli /usr/bin/runstead --output /evidence/local-profile.json
make qualify QUALIFY_ARGS='--evidence /evidence/local-profile.json --manifest /approved/release-subject.json --profile local'
```

For routed/hosted profiles, exercise approved independent allow/deny listeners.
Supply `--supplement` with same-subject, timestamped, trusted operator observations
for `network_cleanup` and, for hosted operation, `hosted_recovery`. A cleanup check
must enumerate removed `namespace`, `tap`, `routes`, `nftables`, `conntrack`, `lease`
objects and link its retained command log. A fenced-recovery check requires
`source_fenced`, `same_machine_id` and `marker_verified` to be true and links the
external fencing receipt. All checks must have `status: PASSED`. The assembler
also requires executed tenant-boundary and backup-restore measurements for hosted
scope. It cannot synthesize those observations from a successful software test.

To make the combined verifier enforce the release gate:

```sh
RUNTIME_VERIFY_REQUIRE_INFRA=1 \
RUNTIME_VERIFY_EVIDENCE=/evidence/routed-profile.json \
RUNTIME_VERIFY_MANIFEST=/approved/release-subject.json \
RUNTIME_VERIFY_RELEASE_BINARY=/approved/release/bin/host-agent \
RUNTIME_VERIFY_PROFILE=routed make verify
```

Absent, malformed, stale or mismatched evidence exits nonzero. Published dev.3,
dev.4 and dev.5 evidence continues to identify its historical binaries; rebuilding,
renaming or improving the software does not refresh that evidence.
