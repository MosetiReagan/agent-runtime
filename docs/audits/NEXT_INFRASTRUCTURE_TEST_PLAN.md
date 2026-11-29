# KVM host qualification

Use a dedicated Linux amd64 node with delegated cgroup v2 CPU, memory, and PID
controllers, KVM and pidfds, systemd 254 or later, and a protected local storage
directory. Routed tests also need a supported uplink, TAP, nftables, and approved
test endpoints. Run first without routing. [Hardware and Jailer prerequisites](../deployment/HARDWARE_REQUIREMENTS.md)

## Transfer the test artifacts

The transfer directory contains the committed test harness, the dev.4 Debian
package from `e6bdcdc`, the signed guest bundle, and their checksums. On the
development machine, set `target` to the authorized KVM test host.

```sh
cd .artifacts/transfer
sha256sum --check --strict SHA256SUMS
target=operator@kvm-test.example.org
scp agent-runtime.bundle 'agent-runtime_0.1.0~dev.4_amd64.deb' \
  agent-runtime-qualification-noble-20261124-dev.4.tar.zst \
  agent-runtime-qualification-noble-20261124-dev.4.tar.zst.sha256 \
  SHA256SUMS "$target:/var/tmp/"
```

On the KVM test host, verify the files and clone the harness.

```sh
cd /var/tmp
sha256sum --check --strict SHA256SUMS
git bundle list-heads agent-runtime.bundle
git clone --branch fix/kvm-qualification-dev4 /var/tmp/agent-runtime.bundle "$HOME/agent-runtime-dev4"
cd "$HOME/agent-runtime-dev4"
git rev-parse HEAD
```

Install the package and guest bundle, generate the test tenant credential,
and start the services. [Qualification guest and host setup](../deployment/QUALIFICATION_GUEST.md)

## Execute the real-guest checks

Run these commands from the cloned harness in the shell that has the exported
`AGENT_RUNTIME_API_KEY`. To add a tenant isolation case, configure a separate
tenant and export its credential as `AGENT_RUNTIME_TEST_OTHER_KEY`. The suite
creates and destroys its own disposable guests.

```sh
cd "$HOME/agent-runtime-dev4"
export RUNTIME_VERIFY_KVM=1
export RUNTIME_VERIFY_CLI=/usr/bin/agent-runtime
export RUNTIME_VERIFY_STORAGE=/var/lib/agent-runtime
export RUNTIME_VERIFY_SOCKET=/run/agent-runtime/host.sock
export RUNTIME_VERIFY_JAIL_ROOT=/var/lib/agent-runtime/jails
export RUNTIME_VERIFY_ARGS='--iterations 2 --parallel 2 --memory 512 --resize-to 3'
qualification_path=/var/lib/agent-runtime/qualification/noble-20261124-dev.4:/usr/sbin:/usr/bin:/sbin:/bin
sudo --preserve-env=RUNTIME_VERIFY_KVM,RUNTIME_VERIFY_CLI,RUNTIME_VERIFY_STORAGE,RUNTIME_VERIFY_SOCKET,RUNTIME_VERIFY_JAIL_ROOT,RUNTIME_VERIFY_ARGS,AGENT_RUNTIME_API_KEY,AGENT_RUNTIME_TEST_OTHER_KEY \
  /usr/bin/env "PATH=$qualification_path" /usr/bin/make verify-infrastructure
```

The suite records boot, execution, stop, restart, filesystem restore, block
and ext4 filesystem growth, cgroup identity and process recovery. The first run reports the
network case as `NOT_RUN` and exits with status 2 if the other cases pass.
Recovery signals only a test VMM created by that invocation, after verifying
its process identity against the protected receipt. Set `--backups` in
`RUNTIME_VERIFY_ARGS` after configuring a test key and replica to exercise
backup recovery.

For the routed run, configure the host's routed networking and allow and deny
listeners on disposable endpoints you control. Confirm both listeners answer
from an approved independent client before measuring denial. Supply their IP-literal HTTP(S)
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
