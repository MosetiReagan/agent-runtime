# Runtime CLI

The Runstead CLI combines local diagnostics with authenticated machine commands. Remote API commands use the local Unix socket by default.

## Configuration

Set RUNSTEAD_API_KEY to the tenant key configured on the host. It must contain at least 32 characters. Set RUNSTEAD_URL to use a different endpoint; it defaults to unix:///run/agent-runtime/host.sock. Remote endpoints require HTTPS. HTTP is accepted only for loopback development proxies.

The former AGENT_RUNTIME_API_KEY and AGENT_RUNTIME_URL environment variables remain fallback aliases.

## Common commands

    runstead version
    runstead doctor --json --storage-path /var/lib/agent-runtime
    runstead artifacts verify --manifest /etc/agent-runtime/artifacts.json \
      --public-key /etc/agent-runtime/publisher-public.pem \
      --signature /etc/agent-runtime/artifacts.sig \
      --release-lock /etc/agent-runtime/firecracker.lock.json --json

The doctor command performs host preflight checks. It does not boot a guest or establish isolation. Verifying a manifest without publisher options checks its content and file digests. Supply both the trusted public key and detached signature to authenticate the publisher; use a release lock to constrain Firecracker and Jailer inputs. See [artifact qualification](../deployment/ARTIFACT_QUALIFICATION.md).

    runstead machines create default 1 512 2
    runstead machines list
    runstead machines inspect MACHINE_ID
    runstead exec MACHINE_ID uname -a
    runstead files upload MACHINE_ID ./local.txt workspace.txt
    runstead files download MACHINE_ID workspace.txt ./downloaded.txt
    runstead machines stop MACHINE_ID
    runstead checkpoints create MACHINE_ID
    runstead machines start MACHINE_ID
    runstead machines delete MACHINE_ID

Machine creation arguments are template, CPU count, memory in MiB, and disk in GiB. File transfers are limited to 8 MiB. Downloads do not overwrite an existing local file. Checkpoints can be created, restored, or deleted only while the machine is stopped.

Additional commands manage machine operations, disk resizing, images, usage, nodes, and backups. Run runstead machines --help for command usage. The CLI prints API responses as JSON; execution streams guest output and returns the guest command's exit status.

Hosted lifecycle requests may be asynchronous. Check machine state or operation results before using a guest. See the [API reference](API_REFERENCE.md) and [OpenAPI schema](openapi.json) for request and response details.
