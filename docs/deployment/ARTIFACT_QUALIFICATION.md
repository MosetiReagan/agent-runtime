# Local artifact qualification

Status: IMPLEMENTED, EXPERIMENTAL; new code has not been built or tested in this
increment because test execution was deferred by the user.

Copy `configs/artifacts.manifest.example.json` outside the repository, replace
all placeholders with actual clean absolute local paths, exact SHA256 digests,
versions and source provenance, and review the distributor's signatures and
supported-release/security-advisory policy independently. The example is
deliberately invalid and refuses verification. Do not turn acknowledgment on
without a real independent provenance review. No dependency version is selected
or pinned by an example.

```sh
make build
bin/agent-runtime artifacts verify --manifest /approved/artifacts.json --json
python3 scripts/collect_qualification.py \
  --output /approved/new-evidence-directory \
  --storage-path /approved/runtime-storage \
  --manifest /approved/artifacts.json
```

Manifest schema 1 supports exactly Firecracker, Jailer, kernel and rootfs for
Linux x86-64. Firecracker/Jailer declared versions must match. Unknown fields,
duplicate JSON keys, trailing JSON, oversized manifests, invalid hashes,
unversioned inputs and symlink path components are rejected. Integrity verification
streams regular nonempty files and detects size/mtime changes while hashing.
Version strings are operator assertions, not executable-binary inspection.

`VERIFIED` from the artifact subcommand means matching local content digests only.
`publisher_authentication` stays `NOT_IMPLEMENTED`; acknowledgment and provenance
references are audit assertions, not verified cryptographic signatures. This is a
trusted local CLI, not race-resistant privileged file staging or tenant input.

Evidence collection runs preflight and a small scratch filesystem probe. It does
not run a test suite or boot a guest. It returns 2 because M0 actual guest gates
remain BLOCKED. It writes a new private directory, captures exact exit codes and
an unsigned SHA256 index. Do not publish topology/paths without review. A copy of
evidence plus its unsigned index can both be forged; this is not an attestation.
