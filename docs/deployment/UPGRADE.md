# Versioned installation and rollback

The archive installer verifies a detached OpenPGP signature and the archive's
SHA-256 digest. It copies the authenticated binaries into a versioned directory
and atomically updates the `current` symlink. Keep the signing verification
keyring in a root-owned protected directory and protect the installation prefix.

```sh
RUNSTEAD_SIGNING_KEY=SIGNING_FINGERPRINT bash scripts/release.sh 0.1.0-dev
```

On the qualified installation host, supply the archive, manifest, signature
and approved public keyring. Run the activation script as the host operator.

```sh
bash scripts/upgrade.sh install 0.1.0-dev \
  runstead-0.1.0-dev-linux-amd64.tar.gz SHA256SUMS SHA256SUMS.asc \
  /etc/agent-runtime/trusted-signing.gpg
```

For the archive layout, set the service's `ExecStart` to
`/opt/agent-runtime/current/bin/host-agent --config /etc/agent-runtime/host.json`.
Keep the selected version and the previous compatible version on disk. Stop or
drain the node according to its workload and take a verified backup before
restarting the service after activation.

```sh
bash scripts/upgrade.sh rollback PREVIOUS_VERSION
```

The version switch changes binaries. Before activating a new version that uses
PostgreSQL, [back up and restore-test the database](CONTROL_PLANE_RECOVERY.md) and plan and apply the version's migrations
with scripts/migrate.sh. The runner serializes migrations and rejects changed
digests for versions it previously recorded. Plan schema and disk compatibility
before rolling binaries back. The installer uses the
existing protected configuration and data paths. Package installation, signature
activation and recovery after interruption still need independent qualification.
