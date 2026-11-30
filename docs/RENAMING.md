# Renaming Agent Computer Runtime to Runstead

The project is now named **Runstead**. This is a naming change, with compatibility
for existing operator configuration and saved artifacts.

| Surface | Runstead name | Compatibility |
| --- | --- | --- |
| GitHub repository | `MosetiReagan/runstead` | Use the new clone URL for future checkouts. |
| Go module | `github.com/MosetiReagan/runstead` | Update imports from `example.org/agent-runtime` and rebuild downstream code. |
| CLI | `runstead` | Builds, installers, and packages also include the former `agent-runtime` command. |
| Python distribution and import | `runstead` | `import agent_runtime` resolves to the same client module and exception classes. Install from `sdk/python`. |
| TypeScript package | `@runstead/client` | Update dependency/import names when adopting this source package. No registry publication is implied. |
| Debian/RPM package | `runstead` | Package metadata declares replacement of the former `agent-runtime` package. |
| Release archive | `runstead-VERSION-linux-amd64.tar.gz` | Use the archive's matching upgrade script and signed manifest. |

## Environment variables

The CLI and Python SDK read `RUNSTEAD_API_KEY`, with `AGENT_RUNTIME_API_KEY` as
a fallback. The CLI reads `RUNSTEAD_URL`, with `AGENT_RUNTIME_URL` as a fallback.
The Python SDK continues to take an explicit `base_url` constructor argument.

Release signing reads `RUNSTEAD_SIGNING_KEY`, falling back to
`AGENT_RUNTIME_SIGNING_KEY`. If both names are set, the nonempty Runstead value
wins. Qualification helpers similarly accept `RUNSTEAD_API_KEY` and
`RUNSTEAD_TEST_OTHER_KEY` with their former names as fallbacks.

## Existing deployments and artifacts

The rename preserves these identifiers:

- `/etc/agent-runtime`, `/var/lib/agent-runtime`, `/run/agent-runtime*`,
  `/usr/lib/agent-runtime`, `/usr/share/doc/agent-runtime`, and the default
  `/opt/agent-runtime` activation prefix.
- The `agent-runtime-*.service` systemd units, sysusers file, and service accounts.
- Existing database schemas, Prometheus metric names, tracing scope, network
  ownership identifiers, guest bootstrap arguments, and credential/signature
  domain strings.

Keep existing configuration and storage in place. The rename does not move data,
start services, change networking, rotate keys, or alter saved backup formats.
An older archive remains subject to its original name, checksums, signatures,
and activation script; do not rename signed files or edit checksum manifests.

Qualification reports and evidence retain their original names and bytes. They
describe the exact binaries and guest images tested before the rename. Build,
sign, verify, and qualify new artifacts through the normal release procedure
before deployment. See [release readiness](RELEASE_READINESS.md),
[installation](deployment/INSTALLATION.md), and [upgrades](deployment/UPGRADE.md).
