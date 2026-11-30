# Contributing to Runstead

Use focused commits and preserve working code. Read docs/PROJECT_STATUS.md first.
Run `make test vet`; distinguish unit/fixture tests from real infrastructure tests.
Record actual command results and blockers in docs/TEST_EVIDENCE.md. Never count
a skipped guest test or mock as hardware validation. Require explicit operator
approval for destructive host actions, services, firewall/network changes. Keep
Jailer/seccomp/resource controls; no benchmark shortcuts. No CLA is configured.
