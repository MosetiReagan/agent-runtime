# Security

Please report suspected vulnerabilities through [GitHub private vulnerability reporting](https://github.com/MosetiReagan/runstead/security/advisories/new). Do not publish exploit details or include live credentials, private keys, or customer data in a public issue.

Include the affected release or source revision, a concise description of impact, and a minimal reproduction using sanitized inputs. The maintainers will use the report to assess affected versions and coordinate a fix and disclosure.

Runstead is community maintained and does not publish a security response SLA. Security fixes target the latest release. Users should review the [threat model](docs/security/THREAT_MODEL.md), [security boundaries](docs/security/SECURITY_BOUNDARIES.md), and [known limitations](docs/KNOWN_LIMITATIONS.md) when evaluating a deployment. MicroVMs reduce risk but do not replace host security, patching, access controls, or deployment-specific validation.
