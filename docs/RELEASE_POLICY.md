# Development versions and release maintenance

`VERSION` is the canonical version. The current development increment is
`0.1.0-dev.6`; the Go API, CLI default build, OpenAPI document and npm SDK use
that SemVer spelling. Python uses its PEP 440 equivalent `0.1.0.dev6`. Debian
packages map it to `0.1.0~dev.6`; RPM uses version `0.1.0` and release `0.dev.6`.
Verification packaging may use an explicit `dev.verify` version without changing
the source increment. `verify_source.py contracts` checks source-version drift.

Keep an authoritative default branch and review implementation changes through
pull requests. Published qualification tags are immutable historical evidence,
including failed tests. Keep dev.3/dev.4 failure records and identify newer
passing artifacts in release notes; never delete or move a published tag to hide
a failed qualification. A new implementation needs a new version and new
artifact-bound qualification before claiming release readiness.

Release archives require `RUNSTEAD_SIGNING_KEY` by default. The explicit
`RUNSTEAD_ALLOW_UNSIGNED=1` escape hatch creates only local developer artifacts;
the signed activation path continues to reject unsigned inputs. Keep production
private signing keys outside CI workers. The verifier uses temporary test keys
and labels its scope as software verification. Every archive includes source
revision metadata, an SPDX inventory and notices for Go and the pinned Go modules.

Workflow actions use full reviewed commit IDs with version comments. The
[original workflow patch](audits/CI_WORKFLOW_PINS.patch) is retained as a change
record and is already applied in this revision. The initial publication
permission constraint was resolved by authorizing GitHub's `workflow` scope.
Go modules use exact versions with committed `go.sum`; npm uses `package-lock.json`. The
supporting PostgreSQL Compose image pins both release and registry index digest.
The container itself needs deployment qualification; a matching PostgreSQL version
is not evidence that that container ran in the database fixture.

Dependabot opens weekly update PRs for Go modules, npm, Docker and GitHub Actions.
Review those PRs under the same policy as manual changes. Review dependency and
advisory status at least monthly and immediately for applicable security fixes.
Resolve immutable references from the publisher, inspect the change and license
obligations, update the lock and notices, run all software checks and restore
drills, then requalify affected host/guest profiles. Keep privileged KVM runners
dedicated and isolated from untrusted pull-request code. Public CI runs software
checks on ephemeral GitHub-hosted workers. Do not add `pull_request_target`
execution of untrusted source or expose signing credentials to forked pull
requests. See [private reporting](../SECURITY.md).

Independent security review, independent installation/recovery and performance
reproduction are release gates requiring other people. A maintainer cannot
self-attest that those external reviews happened by running this repository's
tests. Record reviewer identity, scope, revision, artifacts and outcomes before
closing those gates.

The owner-supplied [second independent review](audits/SECOND_INDEPENDENT_REVIEW_DEV6.md)
is retained for `afacbe6`, with reviewer role, scope, verdict and open findings.
Review completion and remediation/operational acceptance are separate statuses;
new code does not automatically inherit the reviewed revision's verdict.
