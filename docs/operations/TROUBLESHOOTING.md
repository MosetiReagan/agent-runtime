# Troubleshooting

Missing KVM: request a provider-supported host; do not infer access from CPU flags
or create a fake device. Permission errors: qualify the intended authorized host
identity, without global chmod or restriction bypass. Missing Firecracker/Jailer:
stage a matching provenance-verified supported release on an approved host. Read-only
cgroups/missing capabilities: use a properly delegated host. A timeout/hash mismatch
in a real proof remains FAILED until corrected and retested. Raw evidence is under
docs/evidence; no production logs or automatic recovery service exist.
