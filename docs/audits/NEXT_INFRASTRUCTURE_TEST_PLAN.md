# KVM host qualification

Use a dedicated Linux amd64 node with delegated cgroup v2 CPU, memory, and PID
controllers, KVM and pidfds, systemd 254 or later, and a protected local storage
directory. Routed tests also need a supported uplink, TAP, nftables, and approved
test endpoints. Run first without routing. [Hardware and Jailer prerequisites](../deployment/HARDWARE_REQUIREMENTS.md)

## Transfer the exact revision

On the development machine, replace the destination with the operator account
and address of the authorized KVM test host.

```sh
cd /home/boxd/f
mkdir -p .artifacts/transfer
git bundle create .artifacts/transfer/agent-runtime.bundle main
(cd .artifacts/transfer && sha256sum agent-runtime.bundle > SHA256SUMS)
target=operator@kvm-test.example.org
scp .artifacts/transfer/{agent-runtime.bundle,SHA256SUMS} "$target:/var/tmp/"
```

On the test host, run with the software verification prerequisites installed.

```sh
cd /var/tmp
sha256sum --check --strict SHA256SUMS
git bundle list-heads agent-runtime.bundle
git clone --branch main /var/tmp/agent-runtime.bundle "$HOME/agent-runtime"
cd "$HOME/agent-runtime"
git rev-parse HEAD
make verify
bash scripts/package.sh deb 0.1.0-dev.3
```

Install the package as the test-node operator. Stage the approved Firecracker and
Jailer pair, kernel, signed image manifest and guest root disk. Set the manifest
and a real tenant credential digest in the example host configuration. Prepare
the guest image and enable the guest unit inside the image tree.
[Installation](../deployment/INSTALLATION.md) · [Self-hosted configuration](../deployment/SELF_HOSTED.md) · [Image preparation](../../images/base/README.md)

```sh
sudo dpkg -i .artifacts/packages/agent-runtime_0.1.0~dev.3_amd64.deb
sudo systemd-sysusers /usr/lib/sysusers.d/agent-runtime.conf
sudo install -d -m 0700 /var/lib/agent-runtime
sudo /usr/bin/agent-runtime doctor --json --storage-path /var/lib/agent-runtime
# After the protected configuration and signed artifacts are in place:
sudo systemctl start agent-runtime-host.service agent-runtime-api.service
```

## Execute the real-guest checks

Load the qualification tenant credential into `AGENT_RUNTIME_API_KEY` using the
operator's protected file. To add a tenant isolation case, load an independent
tenant credential into `AGENT_RUNTIME_TEST_OTHER_KEY`. Use the operator identity
for the KVM probe and the supervisor receipt checks. The following command
creates and destroys disposable guests on the test node.

```sh
export RUNTIME_VERIFY_KVM=1
export RUNTIME_VERIFY_CLI=/usr/bin/agent-runtime
export RUNTIME_VERIFY_STORAGE=/var/lib/agent-runtime
export RUNTIME_VERIFY_SOCKET=/run/agent-runtime/host.sock
export RUNTIME_VERIFY_JAIL_ROOT=/var/lib/agent-runtime/jails
export RUNTIME_VERIFY_ARGS='--iterations 2 --parallel 2 --resize-to 3'
sudo --preserve-env=RUNTIME_VERIFY_KVM,RUNTIME_VERIFY_CLI,RUNTIME_VERIFY_STORAGE,RUNTIME_VERIFY_SOCKET,RUNTIME_VERIFY_JAIL_ROOT,RUNTIME_VERIFY_ARGS,AGENT_RUNTIME_API_KEY,AGENT_RUNTIME_TEST_OTHER_KEY make verify-infrastructure
```

The suite records actual boot, execution, stop, restart, filesystem restore,
version, disk growth, cgroup identity and process recovery. Recovery signals
only a test VMM created by that invocation, after verifying its process
identity against the protected receipt. Set `--backups` in `RUNTIME_VERIFY_ARGS`
after configuring a test key and replica to exercise backup recovery.

For the routed pass, configure allow and deny listeners on disposable endpoints
you control. Confirm both listeners answer from an approved independent client
so a dead listener cannot count as a denial. Supply their IP-literal HTTP(S)
URLs in a JSON file with `allow` and `deny` arrays and append
`--network-fixture /etc/agent-runtime/qualification-network.json` to
`RUNTIME_VERIFY_ARGS`. The guest image needs curl. Repeat the suite and
retain the observed TAP, namespace, and nftables counters. Exercise port ingress
from an allowed source and a blocked source, and confirm the test namespace,
TAP, routes, conntrack entries and leases disappear after cleanup.
[Routed networking](../architecture/NETWORK_IMPLEMENTATION.md)

For daemon recovery, make a separate persistent test guest, upload a marker,
restart the supervisor service on the dedicated node, and confirm the same
machine ID can read the marker before destroying it. For hosted acceptance,
enroll two qualified nodes, run the organization and placement workflow,
replicate the backup, and exercise the documented external fencing procedure
on the dedicated source. Capture readiness, usage deltas, queue and audit records,
replica integrity and observed cleanup. [Hosted recovery](../deployment/CONTROL_PLANE.md)

Keep the Git revision, package checksum, image and key fingerprints, the
operator's cgroup and network evidence, and `.artifacts/verification` from the
qualified run. Report unexecuted cases as `NOT_RUN` or
`BLOCKED_INFRASTRUCTURE` and measured failures as `FAILED`.
