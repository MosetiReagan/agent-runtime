# Runstead security policy

Runstead v0.1.0 is a community-maintained release. Security fixes target the
latest published version; no commercial support or response SLA is declared.
The [second independent review](docs/audits/SECOND_INDEPENDENT_REVIEW_DEV6.md)
of `afacbe6` reports no new exploitable finding. Later remediation and measured
results are recorded separately. That historical review is not a new audit of
every subsequent build. See [release scope](docs/RELEASE_READINESS.md).

Use GitHub's enabled [private vulnerability reporting](https://github.com/MosetiReagan/runstead/security/advisories/new)
for security defects. Include affected revision/artifact hashes, the relevant
host/guest profile, a minimal reproduction and expected impact. Do not include
live tokens, private keys or customer data. Do not publish exploit details in a
public issue before coordinated disclosure.

The maintainer should triage privately, reproduce on a dedicated host, identify
all affected artifacts, prepare a tested fix and migration/rotation guidance,
and coordinate disclosure and new versioned qualification evidence. Published
failure records and tags remain immutable. Dependency and trust-root maintenance
are described in [release policy](docs/RELEASE_POLICY.md).

Software tests and boot diagnostics alone do not establish malicious-workload
isolation. See [threat model](docs/security/THREAT_MODEL.md),
[qualification](docs/QUALIFICATION.md) and
[hardening profiles](docs/deployment/HARDENING_PROFILES.md).
