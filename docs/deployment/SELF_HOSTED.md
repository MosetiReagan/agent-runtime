# Self-hosted deployment

Qualify the hardware first. The host agent requires Linux x86-64, KVM, cgroup
v2 and kernel pidfds. It starts Firecracker through the matching Jailer from the
operator-verified artifact manifest. [Hardware qualification](HARDWARE_REQUIREMENTS.md)

1. Build or install the runtime binaries. Prepare a trusted ext4 guest image with
   the current guest agent and the guest init unit. Keep Firecracker's
   executable basename stable across updates so the Jailer can find each machine
   directory. [Installation](INSTALLATION.md) and [base image inputs](../../images/base/README.md)
2. Create a root-owned `/etc/agent-runtime/host.json` from the example. Configure
   a SHA-256 digest of a high-entropy tenant API key, capacity and trusted jail
   paths, and the manifest. Use distinct VMM UID and GID ranges reserved for this
   daemon. [Host configuration](../../configs/host.example.json)
3. Delegate CPU, memory and PID controllers under the configured cgroup parent.
   The supplied Linux service uses `DelegateSubgroup=supervisor` on systemd 254+
   and keeps the service's parent free for guest cgroups. A manually launched
   daemon needs an operator-delegated cgroup path with the same controllers.
4. Create the dedicated account from the packaged sysusers definition and
   configure the API service from the gateway example. Validate the complete
   startup gate, then enable both services so they return after reboot:
   `sudo runstead doctor --storage-path /var/lib/agent-runtime --host-config /etc/agent-runtime/host.json`
   and `sudo systemctl enable --now agent-runtime-host.service agent-runtime-api.service`.
   The API is bound to the host service and will not remain up after a failed
   host preflight. The CLI uses the API service's Unix socket.
   [Gateway configuration](../../configs/api.example.json)
5. Set `RUNSTEAD_API_KEY` to the original tenant token before calling
   the CLI. Optional routed networking and backups have separate configuration.
   [Networking](../architecture/NETWORK_IMPLEMENTATION.md) and [Backup and restore](BACKUP_RESTORE.md)

The example enables group access to the client socket. Put authorized local users
in the `agent-runtime-api` group and start a new login session to pick up the group.
The supervisor checks that its caller is the gateway service UID and independently
requires tenant authentication.

```sh
runstead machines create default 1 256 2
runstead machines list
runstead exec MACHINE_ID 'uname -m'
runstead machines stop MACHINE_ID
runstead checkpoints create MACHINE_ID
runstead machines start MACHINE_ID
runstead machines delete MACHINE_ID
```

This walkthrough awaits execution on an independent qualified host. The standalone
runtime can operate without the managed control plane.

The gateway runs as the dedicated service user. The root supervisor accepts
gateway connections on a separate Unix socket and checks the peer UID. It
independently checks each tenant credential and VM ownership. A manually
configured legacy node can omit the gateway user and continue to serve a
root-private Unix socket. Hosted guest relay requires the split configuration.

File metadata remains the default. To use PostgreSQL metadata, apply
`005_runtime_metadata.sql` on the node's chosen database service and configure
`metadata_postgres.service` and a unique `metadata_postgres.namespace` in
the host config. Supply `import_files: true` for an initial migration of an
existing stopped node. The local protected metadata directory still owns the
namespace marker, process coordination and audit log. Preserve those files in
node backups along with the database and jail storage.

Set the guest unit's `--workload-user` to run commands under an existing
non-root account inside the guest. Current guest agents authenticate rotating
per-boot credentials and grow ext4 through the mounted filesystem. Set a correctly
synchronized UTC clock in the image before use.

## First boot and protected prerequisites

Before starting a packaged node, create `/etc/agent-runtime` owned by root, mode 0755, and runtime storage
owned by root, mode 0700, and create the service accounts with
`systemd-sysusers /usr/lib/sysusers.d/agent-runtime.conf`. Generate a tenant token
in a new root-only file under `umask 077` and put only its SHA-256 in `api_keys`.
Retain the plaintext privately for authorized clients; there is no built-in
default token. Install and independently verify the manifest, signature and
publisher public key with `runstead artifacts verify` before selecting them in
`host.json`. A generated qualification publisher is a test trust root only.

Doctor's Firecracker and Jailer lookups must resolve to the approved matching
pair when systemd starts the host, not only in an interactive shell. If they are
kept in a protected versioned artifact directory, create a host-unit drop-in:

```ini
[Service]
Environment=PATH=/var/lib/agent-runtime/qualification/noble-20261124-dev.4:/usr/sbin:/usr/bin:/sbin:/bin
```

Use the actual approved directory, run `systemctl daemon-reload`, and execute
the complete doctor gate under that same PATH. Keep `backend.root` short enough
for jailed Unix socket paths; an overlong path is rejected before provisioning.
Reserve `max_disk_gb` across simultaneous guests and plan additional checkpoint,
backup and replica storage. After enablement, verify both units are enabled and
active, perform a guest lifecycle, and repeat those checks after a maintenance
reboot on the dedicated test host. A source-level unit check is not reboot evidence.

The qualification CLI requires an explicit absolute supervisor socket, for example
`python3 scripts/qualify_runtime.py --socket /run/agent-runtime-supervisor/host.sock --iterations 2 --parallel 2 --output qualification.json`; use the socket actually
configured on the node, a private test tenant and an exclusive output path.
