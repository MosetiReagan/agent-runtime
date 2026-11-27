# Threat model

Assume guest workloads, tenants, and guest images may be malicious. Trusted
operators control the host, supervisor configuration, publisher keys, and
backup keys. Host root can access local workloads and alter local evidence.

| Threat | Implemented control | Open qualification |
|---|---|---|
| VM escape and host compromise | Firecracker/Jailer pin, dedicated VMM identities, and standard Firecracker seccomp | Qualified KVM, kernel and microcode review, seccomp and jail enforcement |
| Cross-tenant access and API authentication bypass | Tenant and role authorization, ownership checks, and scoped credentials | Multi-tenant API, file, checkpoint, and backup regression cases |
| Privilege escalation | Typed operations, Unix peer checks, protected configuration, and a separate unprivileged gateway | Live local socket and service privilege review |
| SSRF, metadata access, and lateral movement | Operator-configured destinations and DNS, default-deny routed IPv4, and per-guest namespaces | Real-guest network denials and allowed traffic |
| CPU, RAM, PID, and disk exhaustion | Admission, cgroup limits, disk allocation caps, and bounded workspace transfers | Enforcement and reclamation under pressure |
| Checkpoint or backup leakage | Tenant ownership, checkpoint digests, encrypted backup replicas, and restore expiry checks | Backup storage access, key rotation, retention, and restore trials |
| Credential leakage | Rotating per-boot guest tokens, short-lived signed relay capabilities, protected logs with request metadata | Secret handling, expiration, and redaction review |
| Malicious image distribution | Signature and digest verification, pinned images, and tenant-scoped hosted image publication | Publisher trust, cache lifecycle, and tampered image cases |
| Control-plane compromise | Fixed node job operations, node-local admission and policy, and a durable local audit log | Compromised-control-plane exercises and external audit retention |
| Host-agent compromise | The separate gateway limits direct access to the supervisor. The root supervisor retains host authority. | Supervisor hardening review and trusted-host rebuild procedure |
| Supply-chain compromise | Firecracker release lock, archive checksums, SPDX inventory, dependency scanning tooling, and signing support | Publisher trust, license audit, and signed activation |

Protected assets include host integrity, tenant data and credentials, service
availability, machine state, image and backup integrity, and the accuracy of audit
and usage records. Host operators own kernel, VMM, and microcode maintenance and
the infrastructure fencing required before recovering a hosted guest elsewhere.
[Security boundaries](SECURITY_BOUNDARIES.md) · [Release readiness](../RELEASE_READINESS.md)
