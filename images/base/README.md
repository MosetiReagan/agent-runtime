# Trusted guest image inputs

For dedicated test nodes, a pinned amd64 guest recipe produces the Ubuntu
root disk, Amazon Linux microVM kernel, and signed test manifest.
[Qualification guest](../../docs/deployment/QUALIFICATION_GUEST.md)

Use an approved x86-64 Linux userland tree and trusted kernel. Populate the
userland in a disposable image-build workspace. Include systemd, e2fsprogs
and iproute2 if the guest will be routed. Record the package versions,
provenance, licenses and published digests.

For the runtime, install the released Linux amd64 `guest-agent` and enable its
unit within the prepared tree. These commands target the image tree.

```sh
root=/approved/trusted-root
install -D -m 0755 bin/guest-agent "$root/usr/local/bin/guest-agent"
install -D -m 0644 deployments/systemd/agent-runtime-guest.service \
  "$root/etc/systemd/system/agent-runtime-guest.service"
systemctl --root="$root" enable agent-runtime-guest.service
bash scripts/build_guest_rootfs.sh --profile base --root-directory "$root" \
  --output /approved/artifacts/rootfs.ext4 --image-version 0.1.0 --size-mib 512
```

The `python` and `node` profiles also check for the corresponding interpreter
in the approved tree. Build each profile into a distinct output. The runtime
guest reads the credential and optional network configuration from the
read-only bootstrap disk. For a non-root workload, create the workload account
in the image and set `--workload-user` on the guest service.

The default `diagnostic` profile takes a tree with Python AF_VSOCK support
that starts `scripts/guest_vsock_echo.py` from init. Use it for the basic hardware
transport proof. [Hardware preparation](../../docs/deployment/HARDWARE_REQUIREMENTS.md)

The helper writes a new ext4 file and runs a read-only consistency check without
mounting it. The sidecar records its digest and profile. Prepare and sign an
artifact manifest before configuring a node. Keep the selected versioned files
available for existing guests. Reproducible guest image generation and boot are
separate qualifications. [Artifact qualification](../../docs/deployment/ARTIFACT_QUALIFICATION.md)
