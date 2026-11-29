# Redacted KVM qualification evidence

The latest installed package is dev.5.2 from the source commit recorded in
`package-provenance.json`. `nonrouted/` and `routed/` are the final complete
infrastructure runs. Networking is deliberately NOT_RUN in the first run.

`ingress-dev5.2/` proves source allow/deny and immediate conntrack cleanup.
`independent-dev5.1/` preserves the earlier failed ingress cleanup, successful
encrypted replica/corruption checks, and completed explicit disk recovery after
the supervisor service restart. `results.first-attempt.json` also retains the
collector's transient API-socket readiness failure; the same guest was recovered
and destroyed after the API was ready. These are observed histories, not a
claim that the earlier package passed every gate.

`dev4-baseline/`, `dev4-minimal/`, `cleanup-before-fix/`, the regression logs,
and `launch-comparison.json` retain the failures used to choose the fixes.
The focused dev.5.1 lifecycle tests use identical lifecycle code to dev.5.2;
the last change only adds reply-source conntrack eviction. Both final suites
exercise persistence, restore and recovery on the installed dev.5.2 package.

`software/` is the clean-checkout make verify run at the final fix commit.
Root-only live infrastructure runs are separate from its unprivileged
infrastructure placeholders. `final-cleanup.json` and `final-metrics.txt`
show zero remaining allocations and stopped test services. Test-only backup
files were removed after their hashes were recorded.

Raw evidence is retained at `/home/ubuntu/kvm-dev5/evidence`; all original
verification directories remain under the checkout's `.artifacts/verification/`.
`evidence-provenance.json` maps these exports to their original file hashes.
SHA256SUMS covers these redacted exports and does not authenticate their origin.
