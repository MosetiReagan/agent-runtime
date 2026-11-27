# Artifact qualification

The repository pins the published Firecracker and Jailer v1.18.0 Linux x86-64
archive and extracted binary digests. The upstream archive was downloaded and
checked against the published SHA-256. The upstream support policy and security
advisories were reviewed on the date recorded in the lock.
[Release lock](../../configs/firecracker.lock.json)
[Upstream release](https://github.com/firecracker-microvm/firecracker/releases/tag/v1.18.0)

Set `release_lock` on the host backend to enforce the version and binary
digests. Use Linux, kernel and root filesystem artifacts trusted for the target
deployment. Keep the Firecracker executable's basename stable across upgrades.

A publisher can sign the exact JSON bytes of a complete image manifest using a
protected Ed25519 private key. Verification also checks the content digest of
each local file.

```sh
agent-runtime artifacts sign --manifest /approved/artifacts.json \
  --private-key /approved/publisher.pem --output /approved/artifacts.sig
agent-runtime artifacts verify --manifest /approved/artifacts.json \
  --signature /approved/artifacts.sig --public-key /approved/publisher-public.pem \
  --release-lock /approved/firecracker.lock.json --json
```

The supervisor uses `artifact_publisher` and `manifest_signature` to verify
the base image. Additional names under `templates` identify signed manifests
with the same Firecracker and Jailer and their own kernel and root filesystem.
The supervisor durably pins each machine's selected image. Keep pinned versions
available for existing guests. Privileged signed inputs must use protected
root-owned paths. [Managed image distribution](CONTROL_PLANE.md)
