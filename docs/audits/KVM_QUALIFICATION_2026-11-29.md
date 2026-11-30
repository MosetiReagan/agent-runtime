# Dev.3 real KVM qualification evidence

**Result: FAILED.** Real KVM and Linux guest boot were observed, but no native runtime guest reached authenticated readiness. This is an observed guest image compatibility failure, not missing KVM infrastructure.

Run date: 2026-11-29 UTC. Harness `7e1f96c7bf53af76e39f28b571a0d88dbb00782f`. Runtime `0.1.0-dev.3`, package `0.1.0~dev.3`; runtime source `926381b` follows the verified release package and release notes. No runtime, harness, kernel, or signed rootfs source/content was modified.

## Reproducible failure

The signed kernel config has `# CONFIG_BLK_DEV_WRITE_MOUNTED is not set` (line 895). Guest `resize2fs 1.47.0` attempts an O_RDWR open of mounted `/dev/vda`, which returns `EBUSY` (errno 16). The dev.3 guest-agent aborts on this startup GrowRoot error before initializing the authenticated vsock listener. Serial journal output reproduces the error repeatedly until systemd stops restarting the service.

The separate shell-init diagnostic used the same unchanged signed image solely to isolate the failure. It observed O_RDONLY success, O_RDWR EBUSY, and real block expansion 2 GiB to 3 GiB with unchanged `df -B1 /` size of **774,307,840 bytes**. This diagnostic is not counted as successful runtime lifecycle or resize acceptance.

## Per-test observations

| Test | Result | Observed evidence / exact reason |
|---|---|---|
| Harness, package, runtime and guest binary provenance | PASSED | Harness 7e1f96c7; trusted dev.3 Debian checksum matches release; runtime reports 0.1.0-dev.3; signed guest-agent hash matches installed package. Source revision 926381b is declared by release notes, not embedded in buildvcs=false binaries. [artifact-provenance-final.json](../evidence/kvm-20261129/run/artifact-provenance-final.json); [artifact-checksums.json](../evidence/kvm-20261129/run/artifact-checksums.json) |
| Signed manifest and Firecracker release lock | PASSED | Publisher authentication and all content hashes verified before and after tests; Firecracker and Jailer v1.18.0. [signed-artifact-verification.json](../evidence/kvm-20261129/run/signed-artifact-verification.json); [artifact-provenance-final.json](../evidence/kvm-20261129/run/artifact-provenance-final.json) |
| Usable KVM and host preflight | PASSED | Root opened /dev/kvm, observed KVM API 12 and created/closed empty VM; documented doctor preflight also passed. [root-kvm-probe.json](../evidence/kvm-20261129/run/root-kvm-probe.json); [hardware-preflight.log](../evidence/kvm-20261129/nonrouted/hardware-preflight.log) |
| Delegated cgroup v2 controllers | PASSED | CPU, memory and PID controllers delegated to test supervisor; real VMM cgroups and limits observed. [baseline.json](../evidence/kvm-20261129/run/baseline.json); [settled-host-observations.json](../evidence/kvm-20261129/run/settled-host-observations.json) |
| Private API and fresh tenant credentials | PASSED | Authenticated empty inventory and API version read succeeded; invalid credential received HTTP 401. Two random test credentials were configured without logging their values. [private-api-list.json](../evidence/kvm-20261129/run/private-api-list.json); [private-api-auth-rejection.json](../evidence/kvm-20261129/run/private-api-auth-rejection.json) |
| Tenant object boundary | PASSED | Second tenant received HTTP 404 for all four initial failed machine records. This proves object access control on those records, not successful live guest isolation. [failed-create-cleanup.json](../evidence/kvm-20261129/run/failed-create-cleanup.json) |
| Initial nonrouted qualification harness | FAILED | 0/2 lifecycle iterations passed. Both creates failed with PROVISIONING_FAILED before readiness; resource and recovery helper cases also failed during create. [report.json](../evidence/kvm-20261129/nonrouted/report.json); [qualified-runtime.json](../evidence/kvm-20261129/nonrouted/qualified-runtime.json); [initial-pass.log](../evidence/kvm-20261129/run/initial-pass.log) |
| Real Linux boot with signed pinned image | PASSED | Direct disposable jailed diagnostic VMM using unchanged signed kernel and rootfs mounted ext4 and started Ubuntu systemd. Normal guest-agent startup then failed. [pinned-guest-serial.log](../evidence/kvm-20261129/run/pinned-guest-serial.log); [journal-diagnostic.serial.log](../evidence/kvm-20261129/run/journal-diagnostic.serial.log) |
| Authenticated guest readiness over vsock | FAILED | Guest agent exits on startup resize2fs EBUSY before ListenVSock; native create times out and returns HTTP 409 PROVISIONING_FAILED. A VMM UDS CONNECT 1024 received EOF. [journal-diagnostic.serial.log](../evidence/kvm-20261129/run/journal-diagnostic.serial.log); [jailed-root-and-vsock-observations.json](../evidence/kvm-20261129/run/jailed-root-and-vsock-observations.json); [qualified-runtime.json](../evidence/kvm-20261129/nonrouted/qualified-runtime.json); [qualified-runtime.json](../evidence/kvm-20261129/routed/qualified-runtime.json) |
| Authenticated commands and file transfer | NOT_RUN | No native API machine reached authenticated RUNNING readiness, so guest command and upload/download acceptance checks were unreachable. [qualified-runtime.json](../evidence/kvm-20261129/nonrouted/qualified-runtime.json); [qualified-runtime.json](../evidence/kvm-20261129/routed/qualified-runtime.json) |
| Stop/start persistence and restart data | NOT_RUN | Lifecycle sequence aborted at machine create; no marker could be uploaded. [qualified-runtime.json](../evidence/kvm-20261129/nonrouted/qualified-runtime.json); [qualified-runtime.json](../evidence/kvm-20261129/routed/qualified-runtime.json) |
| Checkpoint create/restore and restored contents | NOT_RUN | Lifecycle sequence aborted at machine create. [qualified-runtime.json](../evidence/kvm-20261129/nonrouted/qualified-runtime.json); [qualified-runtime.json](../evidence/kvm-20261129/routed/qualified-runtime.json) |
| Firecracker block-device growth, diagnostic only | PASSED | Direct disposable shell-init diagnostic expanded backing disk from 2147483648 to 3221225472 bytes; Firecracker PATCH returned 204 and guest block sectors grew 4194304 to 6291456. This is not a native runtime resize acceptance pass. [disk-growth-diagnostic.json](../evidence/kvm-20261129/run/disk-growth-diagnostic.json); [disk-growth-diagnostic.serial.log](../evidence/kvm-20261129/run/disk-growth-diagnostic.serial.log) |
| Guest filesystem growth | FAILED | df -B1 / remained 774307840 bytes before and after block expansion and attempted resize. resize2fs 1.47.0 exited 1 with EBUSY. O_RDONLY open succeeded while O_RDWR returned errno 16. [disk-growth-diagnostic.serial.log](../evidence/kvm-20261129/run/disk-growth-diagnostic.serial.log); [kernel-resize-compatibility.txt](../evidence/kvm-20261129/run/kernel-resize-compatibility.txt) |
| Jailer UID/GID and chroot identity | PASSED | Observed distinct nonzero assigned VMM UID/GIDs; /proc/PID/root inode/device matched its owned jail and differed from the host root. [routed-host-observations.jsonl](../evidence/kvm-20261129/run/routed-host-observations.jsonl); [jailed-root-and-vsock-observations.json](../evidence/kvm-20261129/run/jailed-root-and-vsock-observations.json) |
| VMM seccomp filter active | PASSED | Settled VMM process status reported Seccomp: 2. A launch-time observer also captured a pre-filter transition; that sample is not treated as a settled VMM result. [settled-host-observations.json](../evidence/kvm-20261129/run/settled-host-observations.json) |
| Kernel CPU, memory and PID limits installed | PASSED | cpu.max=100000 100000; memory.max=671088640 for 512 MiB guests and 402653184 for 256 MiB guests; pids.max=128. Settled VMM recorded 27 CPU throttle periods and 81303 throttled microseconds. [routed-host-observations.jsonl](../evidence/kvm-20261129/run/routed-host-observations.jsonl); [settled-host-observations.json](../evidence/kvm-20261129/run/settled-host-observations.json) |
| Full cgroup resource harness | FAILED | Resource helper aborted at guest create; active kernel values were independently observed, but helper acceptance did not pass. [cgroup-resource-enforcement.log](../evidence/kvm-20261129/nonrouted/cgroup-resource-enforcement.log); [cgroup-resource-enforcement.log](../evidence/kvm-20261129/routed/cgroup-resource-enforcement.log) |
| Memory and PID limits under pressure | NOT_RUN | No ready guest resource workload ran. Reading installed kernel limits does not establish OOM or fork-limit behavior. [settled-host-observations.json](../evidence/kvm-20261129/run/settled-host-observations.json) |
| Termination/recovery harness | FAILED | Both helper runs failed provisioning their owned guest, before upload or pidfd_send_signal. [process-termination-recovery.log](../evidence/kvm-20261129/nonrouted/process-termination-recovery.log); [process-termination-recovery.log](../evidence/kvm-20261129/routed/process-termination-recovery.log) |
| VMM termination with data recovery | NOT_RUN | No ready persistent runtime guest existed for the recovery marker. Diagnostic VMM termination/cleanup is not counted as data recovery. [journal-diagnostic.json](../evidence/kvm-20261129/run/journal-diagnostic.json); [supervisor-restart-attempt.json](../evidence/kvm-20261129/run/supervisor-restart-attempt.json) |
| Independent allow and deny endpoint listeners | PASSED | Both test-owned HTTP listeners returned HTTP 200 and expected marker from each of two independent client namespaces; no Internet deny endpoints were contacted. [network-fixture-setup.json](../evidence/kvm-20261129/run/network-fixture-setup.json); [network-fixture-description.txt](../evidence/kvm-20261129/run/network-fixture-description.txt) |
| Routed qualification with backups enabled | FAILED | Configured --network-fixture and --backups; 0/2 iterations passed because create failed before readiness. [report.json](../evidence/kvm-20261129/routed/report.json); [qualified-runtime.json](../evidence/kvm-20261129/routed/qualified-runtime.json); [routed-pass.log](../evidence/kvm-20261129/run/routed-pass.log) |
| TAP, namespace, route, nftables and lease provisioning | PASSED | Live test VMM namespace contained UP tap0 and uplink0, routes, and expected nft policy; host routes and nft tables plus durable leases were captured. No traffic policy success is implied. [settled-host-observations.json](../evidence/kvm-20261129/run/settled-host-observations.json); [network-64c453eac92c63465e649e6320396fe0-17925.json](../evidence/kvm-20261129/run/network-64c453eac92c63465e649e6320396fe0-17925.json) |
| Observed guest egress allow/deny decisions | NOT_RUN | Configured responsive fixtures were not reached because guest failed before network setup and vsock readiness. Raw harness generic reason says no fixture exercised; it does not mean the fixture was absent. [qualified-runtime.json](../evidence/kvm-20261129/routed/qualified-runtime.json); [report.json](../evidence/kvm-20261129/routed/report.json); [settled-host-observations.json](../evidence/kvm-20261129/run/settled-host-observations.json) |
| Published port ingress allow/deny decisions | NOT_RUN | Publishing policy was configured, but no ready guest listener or published machine could be created. Endpoint preflight responses are not guest ingress results. [network-fixture-description.txt](../evidence/kvm-20261129/run/network-fixture-description.txt); [qualified-runtime.json](../evidence/kvm-20261129/routed/qualified-runtime.json) |
| Supervisor restart marker and VMM survival | NOT_RUN | After recovering capacity, separate persistent create failed with PROVISIONING_FAILED in 62.402 seconds. Marker upload and live supervisor restart were unreachable. No survived/cold-started classification is asserted. [supervisor-restart-attempt.json](../evidence/kvm-20261129/run/supervisor-restart-attempt.json) |
| Encrypted backup and restore | NOT_RUN | Fresh root-only binary key and dedicated local archive/replica directories were configured; --backups was requested. Create failed before any backup or restore. Same-host replica storage is not off-host durability. [qualified-runtime.json](../evidence/kvm-20261129/routed/qualified-runtime.json); [final-cleanup-before-service-stop.json](../evidence/kvm-20261129/run/final-cleanup-before-service-stop.json) |
| Hosted placement, fencing and replica recovery | BLOCKED_INFRASTRUCTURE | Only this host is available/configured for the run; no second qualified dedicated node, enrollment, external fencing endpoint, or off-host replica was supplied. [network-fixture-description.txt](../evidence/kvm-20261129/run/network-fixture-description.txt) |
| Harness cleanup after failed create | FAILED | Each harness run left four FAILED persistent machine records and disks. Because create raised, the harness had no returned machine handle to destroy; these allocations eventually caused CAPACITY_EXCEEDED in the first separate setup attempt. [initial-cleanup-before-operator.json](../evidence/kvm-20261129/run/initial-cleanup-before-operator.json); [routed-cleanup-before-operator.json](../evidence/kvm-20261129/run/routed-cleanup-before-operator.json); [supervisor-restart-attempt1-capacity.json](../evidence/kvm-20261129/run/supervisor-restart-attempt1-capacity.json) |
| Explicit destroy and VMM resource cleanup | PASSED | All nine runtime failed-create machines explicitly destroyed. No live VMM/Jailer process, guest jail, process receipt, address lease, or per-guest cgroup remained. Destroyed metadata retained as audit history. [failed-create-cleanup.json](../evidence/kvm-20261129/run/failed-create-cleanup.json); [routed-failed-create-cleanup.json](../evidence/kvm-20261129/run/routed-failed-create-cleanup.json); [supervisor-attempt-cleanup.json](../evidence/kvm-20261129/run/supervisor-attempt-cleanup.json); [final-cleanup-before-service-stop.json](../evidence/kvm-20261129/run/final-cleanup-before-service-stop.json) |
| Network fixture cleanup and test service shutdown | PASSED | Removed test listeners, namespaces and bridge; runtime TAP/veth/routes/nft tables/leases absent; restored ip_forward=0. Test API and supervisor stopped, MainPID=0, private sockets absent. [network-cleanup-final.json](../evidence/kvm-20261129/run/network-cleanup-final.json); [test-service-stop.json](../evidence/kvm-20261129/run/test-service-stop.json) |
| Credential redaction and source integrity | PASSED | Exact primary and secondary credentials absent from 94 inspected evidence/log files. Git checkout remains clean; original signed inputs reverified unchanged. [credential-redaction-check.json](../evidence/kvm-20261129/run/credential-redaction-check.json); [git-status-final.json](../evidence/kvm-20261129/run/git-status-final.json); [artifact-provenance-final.json](../evidence/kvm-20261129/run/artifact-provenance-final.json) |

## Timings

| Command | Seconds | Result |
|---|---:|---|
| Nonrouted `make verify-infrastructure` | 192.872 | make exit 2; inner verify failure exit 1 |
| Routed and `--backups` `make verify-infrastructure` | 191.397 | make exit 2; inner verify failure exit 1 |
| Separate persistent-guest setup after cleanup | 62.402 | HTTP 409 PROVISIONING_FAILED |

Initial lifecycle create failures: 66.773 s, 67.290 s. Routed lifecycle create failures: 65.881 s, 65.939 s. No successful authenticated guest readiness latency exists. The diagnostic normal boot mounted ext4 at about 0.55 s and started the guest service at about 1.75 s; the first resize failure followed at about 1.81 s. These are serial guest timestamps, not successful API readiness timings.

## Artifact SHA-256

| Artifact | SHA-256 |
|---|---|
| agent-runtime_0.1.0~dev.3_amd64.deb | `ade0b7bf323698c88fc918a0934131d0a024a21cb4420f0eacb91f115dcbf3cd` |
| agent-runtime-qualification-noble-20261124.tar.zst | `e2468621a02af2f49979628ff907b2e02097b8dd435f8a3dfbf6eab978edf3f8` |
| firecracker | `b33f46cd6d88834cf6a4f8d184f08f219809c636236bffd286d233a60602a2ba` |
| jailer | `ddadbaa15b5c942271a83b7040ca7259c8ccf92a9e08d44cce0b86fa407ba460` |
| kernel | `bd8327904d74bb95d02ba2e5ad4a3f4e791a58ec64fb377615e87f645cf82afa` |
| rootfs.ext4 | `b0a5eac2554a0b2d2e1cd7ec78a91bfb1b3f1f1fb2b1dd2500dff41e118bde41` |
| artifacts.json | `8cf3e26025fa6969cd02cef85d407eec6dc5576271df4fae004587a4ba69732b` |
| artifacts.sig | `c6d0c27028e3df3c5f5f8dcb9576c4702e32a1e2ab0fe4383e3aa6c099adfbb9` |
| publisher.pem DER | `56796e330aae485f6139255ad1015fb05065d9f21fad564b6b7ccae9ad554af2` |

## Raw retained verification output

- Initial report: [nonrouted/report.json](../evidence/kvm-20261129/nonrouted/report.json)
- Initial qualified-runtime: [nonrouted/qualified-runtime.json](../evidence/kvm-20261129/nonrouted/qualified-runtime.json)
- Routed report: [routed/report.json](../evidence/kvm-20261129/routed/report.json)
- Routed qualified-runtime: [routed/qualified-runtime.json](../evidence/kvm-20261129/routed/qualified-runtime.json)
- Redacted service journals: [host service journal](../evidence/kvm-20261129/run/agent-runtime-host.service.redacted.log) and [API service journal](../evidence/kvm-20261129/run/agent-runtime-api.service.redacted.log) in `../evidence/kvm-20261129/run/`.

## Setup recovery and cleanup

Installed the missing `conntrack` prerequisite before routed testing. Corrected the diagnostic-only AF_UNIX socket pathname by using a shorter owned jail base. Inspected live namespaces via their owned VMM PID because service-private namespace mount handles were not directly usable from the observer mount namespace. Recovered an expected transient API 502 during service reload with a bounded readiness wait. Destroyed failed-create allocations to clear CAPACITY_EXCEEDED and reran separate persistent-guest setup, which reproduced PROVISIONING_FAILED.

All test VMMs, jails, receipts, network leases, per-guest cgroups, fixture interfaces/namespaces/routes and nft tables were removed. IPv4 forwarding restored to its original value 0. Qualification services are stopped and their sockets removed. Signed artifacts and package remain staged for reproduction. Destroyed machine metadata, protected test keys and configurations remain for audit/reproduction; secret values are outside the evidence directory in root-only files. No encrypted archives were created.

## Next required correction

Publish a new signed guest build whose filesystem growth path is compatible with the pinned kernel mounted-device write policy. Preserve this failed dev.3 evidence and rerun all guest-dependent gates with the corrected artifact identity recorded. Do not count disabled growth, fake readiness, modified unsigned images or configuration-only limits as passing dev.3 qualification.

## Published evidence

The portable [evidence index](../evidence/kvm-20261129/README.md) includes both raw verification directories, the structured summary, artifact digests, redacted service logs and reproduction diagnostics. Original downloaded assets, disks, secret files and cached upstream source are excluded. Raw log command paths describe the test host at execution time.
