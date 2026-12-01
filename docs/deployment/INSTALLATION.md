# Installation

## Community release downloads

The v0.1.0 binary distribution targets Linux amd64. Download these assets from
[the release page](https://github.com/MosetiReagan/runstead/releases/tag/v0.1.0):
`runstead-0.1.0-linux-amd64.tar.gz`, `SHA256SUMS`, `SHA256SUMS.asc` and
`runstead-release-signing-key.asc`. Fetch them over HTTPS from the project
repository. The project key's full fingerprint is:

```text
720B E421 C612 EFBE E1A5 490A 6E5F DAD0 D404 6BD3
```

This is the community project's release key, published through its GitHub
repository; it is not an independently certified publisher identity. Verify
the fingerprint before trusting it. From a directory containing the assets:

```sh
gpg --show-keys --with-fingerprint runstead-release-signing-key.asc
gpg --dearmor --output runstead-release-signing-key.gpg runstead-release-signing-key.asc
gpgv --keyring ./runstead-release-signing-key.gpg SHA256SUMS.asc SHA256SUMS
sha256sum --ignore-missing --check --strict SHA256SUMS
tar -xzf runstead-0.1.0-linux-amd64.tar.gz
./bin/runstead version
bash scripts/install.sh --prefix "$HOME/.local"
```

The archive contains prebuilt binaries and configuration/docs/SDK inputs. To
rebuild Go binaries, clone the tagged source as shown in the README. The prefix
installer copies binaries without starting services. Configure a host with the
[self-hosted guide](SELF_HOSTED.md) before running microVMs; trusted guest images,
kernels, Firecracker and Jailer are supplied by the operator.

Debian and RPM package files are built separately from the binary archive.
They are not covered by the archive's SHA256SUMS or detached signature. Build
packages from the tagged source using the commands below, or verify a separate
package signature and checksum if your distributor publishes them. Packages
install service files but leave unconfigured services stopped. The release's
release-verification.json asset describes checks for the release archive.

## Build and package from source

Build from source using Go 1.25 or later (the minimum in go.mod), Git, Bash,
and Make. Use a complete Go distribution containing LICENSE and PATENTS; the
build collects these files for redistribution notices. The verified release
toolchain is Go 1.27.4; use that pinned version for release builds and
reproduction. Host services require systemd 254 or later.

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
bash scripts/package.sh deb 0.1.0
bash scripts/package.sh rpm 0.1.0
```

Build tools are `dpkg-deb` for Debian and `rpmbuild` for RPM. Packages appear in
`.artifacts/packages` and require manually configured host artifacts and API
keys before service start. Use the [self-hosted procedure](SELF_HOSTED.md) for
the qualified node, guest image, and configuration paths.

A local archive build from a clean checkout emits the binaries, build
information, an SPDX SBOM and a checksum manifest. Use the same Go toolchain
for both builds when verifying reproducibility.

```sh
env -u RUNSTEAD_SIGNING_KEY -u AGENT_RUNTIME_SIGNING_KEY RUNSTEAD_ALLOW_UNSIGNED=1 bash scripts/release.sh 0.1.0
bash scripts/reproduce.sh 0.1.0
```

Set `RUNSTEAD_SIGNING_KEY` to an approved signing fingerprint to sign
the manifest. [Versioned installation and rollback](UPGRADE.md)

## Prerequisites and removal

To build the Linux binaries, install Go 1.25 or later, Git, Bash, and Make.
Use a complete Go distribution containing LICENSE and PATENTS because the build
creates redistribution notices. Python and OpenSSL are not needed for the binary
build. The full verification suite and package builders require additional
tools; see [software verification](../VERIFYING.md).

A running node additionally needs systemd 254+, iproute2, nftables, conntrack,
e2fsprogs, a matching approved Firecracker/Jailer pair, trusted kernel/rootfs
artifacts and delegated cgroup v2. Doctor checks prerequisites; the package does
not download or trust a guest image. PostgreSQL client tools (psql, pg_dump,
pg_restore) are needed only for control-plane migrations/recovery or PostgreSQL
node metadata. On RPM distributions the client package is normally postgresql;
on Debian/Ubuntu use postgresql-client. Install the matching server separately.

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

Community packages use `Runstead Contributors <noreply@github.com>` as project
metadata and the repository's issue tracker for support; the noreply address
is not a support mailbox. Downstream distributors can override Debian Maintainer
and RPM Packager using `RUNSTEAD_PACKAGE_MAINTAINER='Distributor <contact@example.org>'`
with their own contact. A separate commercial identity is not needed to build
a stable community package.
