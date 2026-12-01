#!/usr/bin/env python3
"""Describe the locally built runtime bundle and its Go dependencies."""

import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import subprocess
import uuid


def file_sha256(path):
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def go_modules():
    decoder = json.JSONDecoder()
    remaining = subprocess.check_output(["go", "list", "-deps", "-json", "./cmd/..."], text=True).lstrip()
    modules = {}
    while remaining:
        package, index = decoder.raw_decode(remaining)
        remaining = remaining[index:].lstrip()
        module = package.get("Module")
        if module and not module.get("Main"):
            modules[module["Path"]] = module
    yield from modules.values()


def package(identifier, name, version, checksum=None):
    result = {
        "SPDXID": identifier,
        "name": name,
        "versionInfo": version,
        "downloadLocation": "NOASSERTION",
        "filesAnalyzed": False,
        "licenseConcluded": "NOASSERTION",
        "licenseDeclared": "NOASSERTION",
        "copyrightText": "NOASSERTION",
    }
    if checksum:
        result["checksums"] = [{"algorithm": "SHA256", "checksumValue": checksum}]
    return result


def module_package(identifier, module):
    version = module.get("Version", "local")
    result = package(identifier, module["Path"], version)
    if version != "local":
        result["downloadLocation"] = f"https://pkg.go.dev/{module['Path']}@{version}"
        result["externalRefs"] = [{
            "referenceCategory": "PACKAGE-MANAGER",
            "referenceType": "purl",
            "referenceLocator": f"pkg:golang/{module['Path']}@{version}",
        }]
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    parser.add_argument("version")
    parser.add_argument("output", type=Path)
    parser.add_argument("binaries", type=Path, nargs="+")
    args = parser.parse_args()
    archive_digest = file_sha256(args.archive)
    toolchain = subprocess.check_output(["go", "env", "GOVERSION"], text=True).strip()
    archive_id = "SPDXRef-Bundle"
    components = [package(archive_id, args.archive.name, args.version, archive_digest)]
    components.append(package("SPDXRef-Go", "Go standard library and runtime", toolchain))
    relationships = []

    for number, binary in enumerate(args.binaries, 1):
        identifier = f"SPDXRef-Binary-{number}"
        components.append(package(identifier, binary.name, args.version, file_sha256(binary)))
        relationships.append({
            "spdxElementId": archive_id, "relationshipType": "CONTAINS", "relatedSpdxElement": identifier,
        })

    for number, module in enumerate(sorted(go_modules(), key=lambda entry: entry["Path"]), 1):
        effective = module.get("Replace", module)
        components.append(module_package(f"SPDXRef-GoModule-{number}", effective))

    for dependency in components[1:]:
        identifier = dependency["SPDXID"]
        if not identifier.startswith("SPDXRef-Binary-"):
            relationships.append({
                "spdxElementId": archive_id, "relationshipType": "DEPENDS_ON", "relatedSpdxElement": identifier,
            })

    timestamp = datetime.datetime.fromtimestamp(int(os.environ["SOURCE_DATE_EPOCH"]), datetime.timezone.utc)
    document = {
        "spdxVersion": "SPDX-2.3",
        "dataLicense": "CC0-1.0",
        "SPDXID": "SPDXRef-DOCUMENT",
        "name": f"runstead-{args.version}",
        "documentNamespace": uuid.uuid5(uuid.NAMESPACE_OID, archive_digest).urn,
        "creationInfo": {
            "created": timestamp.strftime("%Y-%m-%dT%H:%M:%SZ"),
            "creators": ["Tool: runstead-sbom"],
        },
        "documentDescribes": [archive_id],
        "packages": components,
        "relationships": relationships,
    }
    args.output.write_text(json.dumps(document, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
