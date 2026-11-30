# Installation

Build from source on Linux x86-64 using Go 1.22+.

```sh
make build
./bin/runstead version
./bin/runstead doctor --json --storage-path /approved/runtime-storage
```

An operator can copy the binaries with `bash scripts/install.sh --prefix /usr`.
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
env -u RUNSTEAD_SIGNING_KEY -u AGENT_RUNTIME_SIGNING_KEY bash scripts/release.sh 0.1.0-dev
bash scripts/reproduce.sh 0.1.0-dev
```

Set `RUNSTEAD_SIGNING_KEY` to an approved signing fingerprint to sign
the manifest. [Versioned installation and rollback](UPGRADE.md)
