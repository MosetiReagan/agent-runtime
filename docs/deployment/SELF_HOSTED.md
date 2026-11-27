# Self-hosted deployment

Qualify the hardware first. The host agent requires Linux x86-64, KVM, cgroup
v2 and kernel pidfds. It starts Firecracker through the matching Jailer from the
operator-verified artifact manifest. [Hardware qualification](HARDWARE_REQUIREMENTS.md)

1. Build or install the runtime binaries. Prepare a trusted ext4 guest image with
   the current guest agent, `resize2fs`, and the guest init unit. Keep Firecracker's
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
   configure the API service from the gateway example. Start the supervisor and
   then the unprivileged API service. The CLI uses the API service's Unix socket.
   [Gateway configuration](../../configs/api.example.json)
5. Set `AGENT_RUNTIME_API_KEY` to the original tenant token before calling
   the CLI. Optional routed networking and backups have separate configuration.
   [Networking](../architecture/NETWORK_IMPLEMENTATION.md) and [Backup and restore](BACKUP_RESTORE.md)

The example enables group access to the client socket. Put authorized local users
in the `agent-runtime-api` group and start a new login session to pick up the group.
The supervisor checks that its caller is the gateway service UID and independently
requires tenant authentication.

```sh
agent-runtime machines create default 1 256 2
agent-runtime machines list
agent-runtime exec MACHINE_ID 'uname -m'
agent-runtime machines stop MACHINE_ID
agent-runtime checkpoints create MACHINE_ID
agent-runtime machines start MACHINE_ID
agent-runtime machines delete MACHINE_ID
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
per-boot credentials and grow ext4 with `resize2fs`. Set a correctly
synchronized UTC clock in the image before use.
