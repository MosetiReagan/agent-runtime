# Incident response

Experimental repository; no deployed runtime or on-call/SLA exists. If a diagnostic
host is suspected compromised, stop tests through existing authorized controls,
preserve kernel/VMM/audit logs and artifact hashes, revoke exposed credentials and
rebuild from trusted media. Preserve forensic evidence before cleanup. Maintainers
must configure a private reporting channel before publication; see SECURITY.md.
Production notification, revocation and recovery procedures are NOT_IMPLEMENTED.
