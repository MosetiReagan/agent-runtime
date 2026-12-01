# Credential and signing-key rotation

Use a maintenance record containing credential IDs and digests, never plaintext
tokens or private keys. Generate tokens with `openssl rand -hex 32` into new
owner-only files under `umask 077`. Keep authenticated request headers in a
protected curl header file (`--header @/protected/admin.headers`) and JSON bodies
in protected files; keep them out of command arguments, logs and Git.

## Tenant credentials and roles

Register the replacement key with the intended organization, user and expiry,
update that client, verify access, then revoke the old ID using the documented
organization/admin key endpoint. Membership and role changes are read from
PostgreSQL for each new request. There is no positive authorization cache.
Once revocation commits, subsequent authentication queries reject the key across
replicas. A request already authenticated, an already-issued relay capability
(at most its 30-second lifetime), or a durably accepted job may finish. Revoke
access at the node/network boundary too when an active compromise requires
immediate interruption. Test the old token returns 401 and tenant isolation holds.

## Node credential: preserve placement and fencing

Prefer `POST /admin/nodes/{id}/credentials` with:

```json
{"previous_sha256":"CURRENT_TOKEN_DIGEST","sha256":"REPLACEMENT_TOKEN_DIGEST"}
```

The compare-and-swap update changes only credential fields. It preserves enabled
state, endpoint, capacity, reservations and last heartbeat, and refuses a source
node with fenced-recovery history. A conflicting old digest returns 409. Stop and
investigate that conflict; do not re-enroll to bypass it.

1. Record node ID, enabled/fenced state, endpoint, capacity, reservations, heartbeat
   and active jobs. Let claimed jobs complete before the maintenance window.
2. Stage the new plaintext token in a root-only file next to the configured node
   token. Retain the old token privately for controlled rollback.
3. Send the credential request with the current administrator credential. Atomically
   replace the configured node token file with the staged file, then restart the
   host service so its outbound worker loads it. The supervisor recovers its
   journaled VMM identities; measure the restart on the qualified host profile.
4. Verify the old token cannot heartbeat or claim work, the new token can, and the
   recorded enabled state, endpoint, capacity and reservations did not change.
   Disabled nodes must remain disabled. Resume placement only through a deliberate
   enrollment decision when fencing and recovery history permit it.
5. For rollback before compromise, reverse the credential compare-and-swap using
   the newly current digest, restore the matching local file, and restart. Never
   restore a compromised token. Remove superseded plaintext after verification.

Legacy `POST /admin/nodes` is an enrollment/update operation, **not** a credential
rotation endpoint: it re-enables the node, resets heartbeat, and replaces endpoint
and capacity fields. It refuses totals below existing reservations and fenced
source recovery history. Do not use it as a shortcut during an incident.

## Administrator credential

The configuration contains one `admin_sha256`, so this rotation has no dual-key
overlap. Keep a protected copy of the previous configuration. Generate a new
token, atomically install a configuration containing its SHA-256, and restart
each control-plane replica in a maintenance window. Until all replicas switch,
keep the administrative listener restricted to the operator. Verify readiness
and an administrative read with the new token and verify the old token gets 403
on **each** replica. Roll back the configuration only if the old key is trusted.

## Guest image publisher and release signing keys

These are separate trust systems: image manifests/descriptors use Ed25519;
release archives use detached OpenPGP signatures over `SHA256SUMS`.

Generate a replacement publisher key offline. Independently verify its full
fingerprint/public-key bytes and record the approval. Re-sign each retained
manifest for its exact installation paths and each required image descriptor.
Keep old guest artifacts and their digests available for existing pinned machines.
Stage the new public key, signed manifests and descriptor records on a dedicated
node, run artifact verification and the selected profile's qualification, then
switch verifier configuration and restart in a controlled window. A node or
registry accepts a single configured publisher key, so do not mix old descriptors
with the new verifier during the cutover. Keep the old trust root only in the
controlled rollback set; do not silently broaden the live trusted-key set.

For OpenPGP, distribute the new public key through an authenticated channel into
the root-owned verification keyring before switching the signing fingerprint.
Build a new version; never re-sign changed bytes under an existing version or
move a published tag. Verify the new signed manifest with `gpgv` and exercise
activation/rollback. The release script requires signing by default. Passphrase
entry uses loopback pinentry; automate via an approved isolated signing agent,
not a passphrase in command arguments. Remove retired live trust only after
retained artifacts and rollback policy have been reconciled.

Guest backup encryption-key rotation uses the keyring's previous-key support;
retain every key needed by retained backups and run an actual old-backup restore
before deleting a key. See [backup recovery](../deployment/BACKUP_RESTORE.md).

## Relay and billing keys

The control-plane relay signing key is an Ed25519 private key referenced by
`relay_signing_key`. Generate a replacement offline. First stage its public key
on every supervisor configured with `relay_public_key`, then restart those
supervisors in a maintenance window and verify their trust configuration. Each
verifier supports a single key: relay requests signed by the old control plane
will fail during this bounded cutover. Install the private key owned by the
control-plane service account, mode 0600, in a root-managed non-writable parent;
then restart each control-plane replica and exercise a guest relay request.
Confirm capabilities signed with the retired key fail. A root-owned 0600 file
cannot be read by the packaged unprivileged control-plane service.
Capabilities expire after 30 seconds, so do not assume old capabilities survive
the cutover. Roll back only to a key that remains trusted and has not been
exposed.

The billing HMAC key is a 32-byte, service-owned 0600 file referenced by the billing
`key_file`. Coordinate the replacement with the receiver first. Stage it in a root-managed
parent, make the private file readable only by the control-plane service account,
and confirm the receiver's overlap/cutover policy. Restart replicas one at a time,
verify a signed usage delivery is accepted exactly once, and confirm repeated
idempotency keys are deduplicated. An old signature must be rejected once the
receiver retires the old key; replay deduplication alone does not prove rotation. Keep the prior key only for
the documented rollback window and remove it after the receiver confirms the
cutover.

## Release key ceremony

Create release OpenPGP and image-publisher keys on an offline, access-controlled
signing workstation. Record the full fingerprints, creation dates, algorithm,
escrow custodians and revocation-certificate locations in the private release
record. Publish the verification fingerprint and armored public key through the
authenticated release repository and the signed release notes; consumers pin
that fingerprint in a dedicated `gpgv` keyring before accepting an archive.
Store an offline revocation certificate with the escrow record. If a key is
lost or suspected compromised, revoke it, publish the new fingerprint through
the same authenticated channels, and issue a new version with newly generated
signatures; never re-sign changed bytes or move a tag. An approved isolated
signing agent or HSM-backed `gpg-agent`/PKCS#11 provider may hold the private key;
CI must receive signatures only as completed release artifacts.
