# Primary sources consulted

Use these primary sources when selecting and qualifying artifacts. Runtime
implementation used the upstream Jailer documentation and source to check
network namespace arguments, cgroup paths and device-node cleanup. Qualification
must use a matching, supported Firecracker and Jailer release.
- Linux KVM API: https://docs.kernel.org/virt/kvm/api.html
- Firecracker getting started: https://github.com/firecracker-microvm/firecracker/blob/main/docs/getting-started.md
- Jailer: https://github.com/firecracker-microvm/firecracker/blob/main/docs/jailer.md
- Jailer device and directory setup: https://github.com/firecracker-microvm/firecracker/blob/main/src/jailer/src/env.rs
- vsock: https://github.com/firecracker-microvm/firecracker/blob/main/docs/vsock.md
- Production host guidance: https://github.com/firecracker-microvm/firecracker/blob/main/docs/prod-host-setup.md
- Release policy: https://github.com/firecracker-microvm/firecracker/blob/main/docs/RELEASE_POLICY.md

The current diagnostic code and example commands require verification against
these primary sources on the selected pinned release. No upstream recipe or
release-support claim is represented as this project's executed evidence.
