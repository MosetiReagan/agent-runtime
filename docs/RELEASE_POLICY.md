# Community releases and release maintenance

`VERSION` is the canonical version. The current community version is
`0.1.0`; the Go API, CLI default build, OpenAPI document and SDKs use that
version. Debian packages use `0.1.0`; RPM uses version `0.1.0` and release `1`.
Verification packaging may use an explicit `dev.verify` version without changing
the source increment. `verify_source.py contracts` checks source-version drift.

Keep an authoritative default branch and review implementation changes through
pull requests. Published qualification tags are immutable historical evidence,
including failed tests. Keep dev.3/dev.4 failure records and identify newer
passing artifacts in release notes; never delete or move a published tag to hide
a failed qualification. A new implementation needs a new version. Any
hardware-qualified deployment claim requires evidence for that exact
binary/guest/profile combination.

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

## Community publication checklist

A stable community release needs a clean tagged candidate, passing software
and packaging checks, an exercised installation/quickstart, applicable licenses
and notices, signed checksums/public verification key, release notes and a
private vulnerability-reporting route. Record final artifact hashes and actual
command outcomes with the release. Publish SDK packages as GitHub assets unless
registry publication is separately configured; a package-content dry-run does
not publish to PyPI or npm.

Community packages use project contributor metadata and the issue tracker for
support. Downstream distributors may supply their own maintainer contact.
Community publication does not require provisioning a hosted service, adopting
commercial SLOs, an offline key ceremony, or independent operator acceptance.
Keep the signing private key protected and publish only the verification key.

Release notes must distinguish supported distribution platforms and tested
configurations from unqualified optional profiles. Retain exact artifact
identities and all relevant failed trials. No missing or failed hardware test
may be relabelled as passing to simplify publication.

Independent security review, guided installation/recovery and performance
reproduction are deployment-assurance activities. They are not universal
blockers for a community source/binary release. A maintainer still cannot
self-attest that an independent review happened: record reviewer, scope,
revision, artifacts and outcomes whenever making that claim. Operators offering
production guarantees should complete the acceptance work applicable to their
own deployment and objectives.

The owner-supplied [second independent review](audits/SECOND_INDEPENDENT_REVIEW_DEV6.md)
is retained for `afacbe6`, with reviewer role, scope, verdict and open findings.
Review completion and remediation/operational acceptance are separate statuses;
new code does not automatically inherit the reviewed revision's verdict.
