# Stage the qualification guest

The Linux amd64 test guest combines Canonical's Ubuntu 24.04 minimal userland,
Amazon Linux's 6.18 microVM kernel, the dev.4 guest agent, and the
reviewed Firecracker and Jailer 1.18.0 pair. The bundle includes the binary
manifest signed with a local test key, its public key, the kernel config,
source and license records, and a host configuration template.
[Pinned inputs](../../images/qualification/inputs.lock.json)

The disk contains Python 3, curl, iproute2, e2fsprogs, systemd, and the
enabled guest service. The guest agent configures the network only when the
runtime supplies a network bootstrap record. Cloud-init, SSH, networkd,
systemd-resolved, and package-update timers are disabled inside the image.
The test node supplies its own API credential. The guest receives its boot
credential on the runtime's read-only bootstrap drive.

## Install on a dedicated KVM test host

Transfer the compressed qualification bundle, its checksum file, and the
dev.4 Debian package to an authorized Debian or Ubuntu amd64 KVM host. Verify the
outer checksum against the trusted development copy before unpacking.
Use a fresh dedicated test host with systemd 254 or later, Python 3.11 or
later, make, `jq`, OpenSSL, GNU tar, and zstd. The preflight uses
iproute2, nftables and e2fsprogs. The hardware requirements cover KVM and
delegation.
[Hardware requirements](HARDWARE_REQUIREMENTS.md)

On the dedicated dev.3 test node, stop its test API and supervisor before
installing dev.4. The new manifest uses a versioned directory so the failed
dev.3 artifacts remain available for reproduction. Use the new host template
when pointing the test services at the dev.4 artifacts.

```sh
cd /var/tmp
name=agent-runtime-qualification-noble-20261124-dev.4
sha256sum --check --strict "$name.tar.zst.sha256"
stage=$(mktemp -d)
tar --zstd -xf "$name.tar.zst" -C "$stage"
cd "$stage/$name"
sha256sum --check --strict SHA256SUMS
sudo dpkg -i '/var/tmp/runstead_0.1.0~dev.4_amd64.deb'
sudo systemd-sysusers /usr/lib/sysusers.d/agent-runtime.conf

dest=/var/lib/agent-runtime/qualification/noble-20261124-dev.4
sudo install -d -m 0755 "$(dirname "$dest")"
sudo mkdir -m 0755 "$dest"
sudo install -m 0755 firecracker jailer "$dest/"
sudo install -m 0644 kernel artifacts.json artifacts.sig publisher.pem firecracker.lock.json "$dest/"
sudo cp --sparse=always rootfs.ext4 "$dest/rootfs.ext4"
sudo chmod 0644 "$dest/rootfs.ext4"
sudo /usr/bin/runstead artifacts verify \
  --manifest "$dest/artifacts.json" --signature "$dest/artifacts.sig" \
  --public-key "$dest/publisher.pem" --release-lock "$dest/firecracker.lock.json"

umask 077
export RUNSTEAD_API_KEY=$(openssl rand -hex 32)
digest=$(printf '%s' "$RUNSTEAD_API_KEY" | sha256sum)
jq --arg digest "${digest%% *}" '.api_keys[0].sha256 = $digest' \
  host.qualification.example.json > "$stage/host.json"
sudo install -d -m 0755 /etc/agent-runtime
sudo install -m 0600 "$stage/host.json" /etc/agent-runtime/host.json
sudo install -m 0644 /usr/share/doc/agent-runtime/examples/api.example.json /etc/agent-runtime/api.json
qualification_path="$dest:/usr/sbin:/usr/bin:/sbin:/bin"
sudo /usr/bin/env "PATH=$qualification_path" /usr/bin/runstead doctor \
  --json --storage-path /var/lib/agent-runtime
sudo systemctl daemon-reload
sudo systemctl start agent-runtime-host.service agent-runtime-api.service
for attempt in $(seq 30); do
  if sudo test -S /run/agent-runtime/host.sock; then break; fi
  sleep 1
done
sudo --preserve-env=RUNSTEAD_API_KEY /usr/bin/runstead machines list
```

Keep the test API credential in the current shell for the infrastructure
suite. The suite creates its own guests and exercises their lifecycle,
execution, storage, isolation and recovery.
[Exact qualification commands](../audits/NEXT_INFRASTRUCTURE_TEST_PLAN.md)

## Rebuild the same disk

Use Linux amd64 with Python 3.11 or later, fakeroot, e2fsprogs 1.47.0, GNU tar,
curl, the Canonical `ubuntu-cloudimage-keyring`, GnuPG, RPM and rpm2cpio,
GNU cpio, and OpenSSL. The dev.4 archive is pinned to revision `e6bdcdc`.
Use the original release archive or rebuild it at that revision with Go 1.27.4.
Vendor downloads are cached and rechecked against their pins and signatures.

```sh
release=.artifacts/runstead-0.1.0-dev.4-linux-amd64
fakeroot -- python3 scripts/build_qualification_guest.py \
  --runtime-archive "$release/${release##*/}.tar.gz" \
  --cache .artifacts/qualification-inputs-20261124 \
  --output .artifacts/qualification-rebuild
```

The build fixes the filesystem parameters, UUID, directory seed, and inode
timestamps. A default rebuild generates a temporary Ed25519 test key. Pass
the same protected Ed25519 PEM file with `--signing-key` to reproduce the
signed manifest as well as the disk. The test node uses the public key from
the bundle verified against the trusted transfer checksum.

The Ubuntu inventory records the exact source package and copyright-file
hash for every installed Ubuntu binary package. The bundle includes the
licensed Firecracker notices, the matching kernel source RPM location and its
GPL notices, and the runtime and Go notices.


Rebuilding this historical bundle now requires explicit
`--acknowledge-provenance` after reviewing its pinned inputs. A generated test
publisher key is labeled throwaway-only and is not production trust. The pinned
runtime archive and historical evidence remain unchanged. New restricted guest
or host capability settings require a new signed image and the
[hardening qualification procedure](HARDENING_PROFILES.md).
