# Versioned installation and rollback

The archive activation script verifies the detached signature and checksum manifest before installing binaries under a versioned release directory. It updates the current symlink atomically. Protect the installation prefix and the root-owned signing keyring.

For a release archive, checksum manifest, signature, and trusted keyring already verified from the official release page, run the activation command as root:

    sudo bash scripts/upgrade.sh install 0.1.0 \
      runstead-0.1.0-linux-amd64.tar.gz \
      SHA256SUMS SHA256SUMS.asc \
      /etc/agent-runtime/trusted-signing.gpg

The default prefix is /opt/agent-runtime. The service configuration must point to the selected release, for example /opt/agent-runtime/current/bin/host-agent. Adjust the service unit to match the prefix and config path used by your deployment.

Keep the current and previous compatible versions on disk. Drain or stop workloads according to your operating procedure and take a verified backup before switching versions.

To switch back to a previously installed version:

    sudo bash scripts/upgrade.sh rollback PREVIOUS_VERSION

The version switch changes binaries. Before activating a version that uses PostgreSQL migrations, back up and restore-test the database, review the migration plan, and apply required migrations with scripts/migrate.sh. Confirm schema and disk compatibility before rolling binaries back. The installer preserves configuration and data paths. Requalify the selected binary, guest image, and host profile after an upgrade.
