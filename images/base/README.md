# Trusted diagnostic image inputs

Status: EXPERIMENTAL tooling; no bootable image is distributed or verified.

`scripts/build_guest_rootfs.sh` populates a new ext4 regular file from an
operator-supplied trusted Linux root directory using `mkfs.ext4 -d`; it does not
mount filesystems, install packages, run guest code or download artifacts. The
source root must already contain a working `/sbin/init`, x86-64 userland, Python
with AF_VSOCK, CA/packages appropriate to the image, and the diagnostic echo script
at `/usr/local/lib/agent-runtime/guest_vsock_echo.py`. Init must launch that script.
Do not include host secrets, cloud tokens, SSH private keys or shell history.

The operator supplies all userland package origins and a kernel compatible with
the selected Firecracker release. Record package manifests, licenses and trusted
published hashes/signatures independently. A self-generated SHA256 is not image
publisher authentication. The runtime image needs the current Go guest agent
installed and started by init. Include `resize2fs` for the mounted ext4 root
filesystem and `iproute2` for routed guests. The provided systemd unit supports
orderly shutdown. Rebuild older runtime images to use the read-only bootstrap
drive, exposed as `/dev/vdb`. The legacy token file is
still accepted by the guest binary for boots without the bootstrap argument.

```sh
bash scripts/build_guest_rootfs.sh \
  --root-directory /approved/trusted-root \
  --output /approved/artifacts/rootfs.ext4 \
  --image-version 0.1.0 --size-mib 512
```

The output must not exist. Keep its parent directory protected against untrusted
writers. Failed builds retain the new incomplete image for inspection. Sidecar
metadata records its digest, size and explicit unverified boot/reproducibility
status. This helper is not yet tested, reproducible, a package manager, a signed
image pipeline or a runtime provisioning service. Image boot remains BLOCKED.
