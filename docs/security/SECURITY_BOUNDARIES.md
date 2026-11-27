# Security boundaries

Status: EXPERIMENTAL design. No remote API, privileged daemon, guest command
agent or multi-tenant boundary has been implemented.

The proof tool does not launch a process or accept remote requests. It requires
local operator confirmation of an existing dedicated jailed VMM and trusted staged
artifact hashes. Confirmation is not independent evidence of Jailer enforcement;
that report field remains BLOCKED until process/cgroup/identity verification is
implemented. No network device is attached by the proof. A successful echo proves
only actual guest transport/readiness. The operator owns VMM stop/cleanup.

Runtime requirements: dedicated per-machine identities/directories/disks, Jailer,
seccomp, cgroups, netns, explicit egress filtering, narrow Unix privileged interface,
API/guest authentication and tenant authorization. Never accept arbitrary host
paths, UIDs, root shell commands or raw VMM/firewall configuration remotely.
