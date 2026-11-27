# Threat model — M0 draft

Assume guest workloads, tenants and guest images may be malicious. Host root can
access local workloads; no confidential-computing guarantee or resistance to all
VM escapes is claimed. Diagnostics are local trusted-operator tools, not a hosted
execution API. Runtime controls below do not yet exist.

| Threat | Required control | Current status |
|---|---|---|
| VM escape/host compromise | patched KVM/VMM/microcode, Jailer, seccomp, unprivileged VMM | BLOCKED real qualification |
| Cross-tenant access | tenant-scoped API, storage ownership, VM/netns isolation | NOT_IMPLEMENTED |
| Privilege escalation | narrow authenticated Unix helper, strict configuration, no host shell RPC | NOT_IMPLEMENTED |
| SSRF/metadata/lateral movement | destination/DNS/IPv6 filtering, real guest connectivity tests | NOT_IMPLEMENTED |
| CPU/RAM/PID exhaustion | admission and cgroup enforcement | NOT_IMPLEMENTED |
| Disk exhaustion | enforced quotas, bounded logs/uploads/checkpoint retention | NOT_IMPLEMENTED |
| Snapshot leakage | authorization, encryption, integrity, retention | NOT_IMPLEMENTED |
| Credential leakage | per-boot short-lived credentials, log redaction | NOT_IMPLEMENTED |
| Malicious image distribution | signed provenance plus verified content digests | diagnostic hash comparison IMPLEMENTED; provenance NOT_IMPLEMENTED |
| Control-plane/API compromise | tenant authz, local node policy caps, immutable audit | NOT_IMPLEMENTED |
| Host-agent compromise | least privilege, reduced privileged boundary and owned resources | NOT_IMPLEMENTED |
| Supply-chain compromise | pinned supported dependencies, SBOM, scanning, signatures | NOT_IMPLEMENTED |

Assets: host integrity, tenant data/secrets, availability, image/snapshot trust,
machine state and audit/usage integrity. Boundaries: caller/API, API/node socket,
privileged host/VMM, host/guest, tenant/tenant and storage/backup key service.
Compromised control plane must not be able to submit arbitrary host operations.

Residual risk: no deployed runtime, authenticated guest protocol, enforcement,
security review or regression suite. A local unit pass never qualifies isolation.
Treat host audit topology as potentially sensitive before publishing.
