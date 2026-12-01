# Installation

Build from source on Linux x86-64 using Go 1.25 or later (the minimum in
`go.mod`). The verified release toolchain is Go 1.27.4; use that pinned version
for release builds and reproduction. Host services require systemd 254 or later.

```sh
make build
./bin/runstead version
./bin/runstead doctor --json --storage-path /approved/runtime-storage
```

An operator can copy the binaries with `bash scripts/install.sh --prefix /usr`.
This source installer intentionally does not install or enable systemd units;
use a Debian/RPM package for service files, or copy the units and run
`systemctl enable --now` explicitly. It has no uninstall side effect: remove
the installed binaries from the selected prefix after stopping any services.
The package builders provide the same binaries, the host, API gateway and
control-plane units, example configuration, the guest unit, the rootfs
builder, and the PostgreSQL migrations.

```sh
bash scripts/package.sh deb 0.1.0-dev
bash scripts/package.sh rpm 0.1.0-dev
```

Build tools are `dpkg-deb` for Debian and `rpmbuild` for RPM. Packages appear in
`.artifacts/packages` and require manually configured host artifacts and API
keys before service start. Use the [self-hosted procedure](SELF_HOSTED.md) for
the qualified node, guest image, and configuration paths.

A local archive build from a clean checkout emits the binaries, build
information, an SPDX SBOM and a checksum manifest. Use the same Go toolchain
for both builds when verifying reproducibility.

```sh
env -u RUNSTEAD_SIGNING_KEY -u AGENT_RUNTIME_SIGNING_KEY RUNSTEAD_ALLOW_UNSIGNED=1 bash scripts/release.sh 0.1.0-dev
bash scripts/reproduce.sh 0.1.0-dev
```

Set `RUNSTEAD_SIGNING_KEY` to an approved signing fingerprint to sign
the manifest. [Versioned installation and rollback](UPGRADE.md)

## Prerequisites and removal

Install `make`, Git, Python 3.11+, OpenSSL and the pinned Go toolchain for source
builds. A node additionally needs systemd 254+, iproute2, nftables, conntrack,
e2fsprogs, a matching approved Firecracker/Jailer pair, signed kernel/rootfs
artifacts and delegated cgroup v2. Doctor checks prerequisites; the package does
not download or trust a guest image. PostgreSQL client tools (`psql`, `pg_dump`,
`pg_restore`) are needed only for control-plane migrations/recovery or PostgreSQL
node metadata. On RPM distributions the client package is normally `postgresql`;
on Debian/Ubuntu use `postgresql-client`. Install the matching server separately.

Packages create service accounts and reload systemd but deliberately do not
start unconfigured services. After installing protected configuration, credentials,
artifacts and any required systemd drop-ins, explicitly enable the configured
units using the self-hosted or control-plane procedure. Package removal stops
its units but preserves `/etc/agent-runtime` and `/var/lib/agent-runtime`; review
and separately remove retained keys/data only after backup and retention decisions.

For a prefix-only source installation, stop services using its binaries, then
remove only `PREFIX/bin/runstead`, `PREFIX/bin/agent-runtime` and the four
installed executables in `PREFIX/lib/agent-runtime` (`host-agent`, `guest-agent`,
`runtime`, `control-plane`). Remove the directory only if empty. Do not recursively
remove a shared prefix, configuration or runtime storage. The source installer
never installs units, service accounts, keys or images.

Development packages use a non-support noreply maintainer address and point to
the project's repository for support. A stable package build requires
`RUNSTEAD_PACKAGE_MAINTAINER='Approved maintainer <verified-address@example.org>'`
with an actual distributor-approved contact; replace the explanatory example.
The same field is used for Debian Maintainer and RPM Packager. Production
contact and signing ownership cannot be inferred from a repository author name.
