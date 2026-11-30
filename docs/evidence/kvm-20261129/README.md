# Real KVM qualification — November 29, 2026

**Qualification result: FAILED.** KVM and real Linux boot were observed, but the
pinned guest agent failed initial filesystem growth before authenticated readiness.

- [Full findings and per-test table](../../audits/KVM_QUALIFICATION_2026-11-29.md)
- [Structured summary: 33 observations](summary.json)
- [Nonrouted raw report](nonrouted/report.json) and [qualified-runtime.json](nonrouted/qualified-runtime.json)
- [Routed and backup-enabled raw report](routed/report.json) and [qualified-runtime.json](routed/qualified-runtime.json)
- [Artifact SHA-256 digests](run/artifact-checksums.json) and [package/guest provenance](run/artifact-provenance-final.json)
- [Guest startup failure journal](run/journal-diagnostic.serial.log)
- [Block and filesystem growth diagnostic](run/disk-growth-diagnostic.serial.log)
- [Settled VMM and cgroup observations](run/settled-host-observations.json)
- [Host service journal](run/agent-runtime-host.service.redacted.log) and [API service journal](run/agent-runtime-api.service.redacted.log)
- [Final resource cleanup](run/final-cleanup-before-service-stop.json) and [service shutdown](run/test-service-stop.json)
- [Publication provenance](publication.json) and [published evidence checksums](SHA256SUMS)

The release identity is harness `7e1f96c7bf53af76e39f28b571a0d88dbb00782f`,
runtime `0.1.0-dev.3`, and the trusted release Debian package declared from
`926381bc1370c58c4e146ff7c71833f9a4f3451a`. The package and signed guest bundle
checksums match the qualification release; the guest-agent binary in the signed
disk matches the installed package.

`run/` retains observed logs, reports, host/network snapshots, and diagnostic
scripts. Raw command paths remain as executed on the test host; summary references
and Markdown links are portable within this repository. Diagnostic shell-init
runs isolate the resize failure and are not native runtime acceptance passes.
The test counts describe observations with different scopes, not 33 independent
release acceptance gates.

Release binaries, root disks, API credentials, backup keys and cached upstream
source are excluded. Service logs were redacted; publication is additionally
checked against protected test credentials before committing.

Verify the published evidence from this directory:

```sh
sha256sum --check --strict SHA256SUMS
```
