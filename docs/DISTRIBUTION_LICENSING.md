# Distribution licensing and provenance

First-party Runstead source is Apache-2.0 under the root LICENSE and NOTICE,
which identify Runstead Contributors as the first-party copyright holder. Those
notices apply at repository scope; absence of a per-file header does not assign
third-party code to Runstead. New standalone files may use
`SPDX-License-Identifier: Apache-2.0`; imported source retains its original notice.
There is no CLA. Contributors may use DCO 1.1 sign-off as described in
[contributing](../CONTRIBUTING.md); this is not a retroactive ownership claim.

Release archives and Debian/RPM packages retain LICENSE, NOTICE and GO-NOTICES.
The SPDX inventory records first-party Apache-2.0, recognized declared module
licenses, actual dependency versions, source download locations and Go package
URLs. Unknown or composite licenses remain NOASSERTION for reviewer assessment;
licenseConcluded is not an automated legal conclusion. GO-NOTICES retains the
actual license/patent files from the pinned compiler and built module graph.
`go.sum` also contains checksums needed by transitive and test module graphs;
`go mod tidy` is the authority for removal, not filename or brand heuristics.

The source archive includes the TypeScript SDK source and lockfile. npm package
contents are separately checked with `npm pack --dry-run --json`; only compiled
`dist`, package metadata, README, LICENSE and NOTICE are intended for publication.
Build and run SDK tests before packaging. A dry run does not publish to npm.

Guest images, kernels and Firecracker/Jailer have their own redistribution and
source obligations. Retain the pinned guest inventory, source locations and
copyright records; a first-party Apache notice does not replace them. Historical
qualification test keys do not establish production signing ownership.

Runstead and bundled dependencies contain standard cryptography. Before an
actual distribution, the release owner must obtain the export/import and
sanctions assessment applicable to the distributor, destination and artifact,
and retain any required classification, notification or authorization record.
The repository makes no jurisdiction-specific export classification or blanket
exemption claim. This decision belongs in the private release record alongside
the approved publisher fingerprints and custodians.
