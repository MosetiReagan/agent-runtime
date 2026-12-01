# Contributing to Runstead

Use focused commits and preserve working code. Read docs/PROJECT_STATUS.md first.
Run `make test vet`; distinguish unit/fixture tests from real infrastructure tests.
Record actual command results and blockers in docs/TEST_EVIDENCE.md. Never count
a skipped guest test or mock as hardware validation. Require explicit operator
approval for destructive host actions, services, firewall/network changes. Keep
Jailer/seccomp/resource controls; no benchmark shortcuts. No CLA is configured.

Contributors may sign submissions with `git commit -s` after reviewing the Developer
Certificate of Origin 1.1. A sign-off attests to the contributor's right to submit
the work; do not add another person's sign-off or amend historical authorship.
First-party source is covered by the repository Apache-2.0 LICENSE and NOTICE;
per-file SPDX headers are encouraged for new standalone files. Preserve every
third-party license and keep guest/kernel licensing separate. See
[distribution licensing](docs/DISTRIBUTION_LICENSING.md).
