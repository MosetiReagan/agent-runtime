#!/usr/bin/env python3
"""Evaluate trusted operator evidence against an exact release artifact manifest.

This validates the scope, completeness, identity and freshness of evidence. It
does not authenticate its author: obtain both inputs through an authenticated
operator or CI channel. Software and transport-proof reports are not accepted.
"""

import argparse
import datetime
import hashlib
import json
from pathlib import Path
import re


ARTIFACTS = frozenset(("runtime", "guest_kernel", "guest_rootfs", "firecracker", "jailer"))
BASE = ("lifecycle", "jailer_enforcement", "cgroup_resources", "process_recovery", "cleanup")
PROFILES = {
    "local": BASE,
    "routed": BASE + ("network_enforcement", "network_cleanup"),
    "hosted": BASE + ("network_enforcement", "network_cleanup", "tenant_isolation", "hosted_recovery", "backup_restore"),
}


def load_json(path):
    path = Path(path)
    if path.stat().st_size > 4 * 1024 * 1024:
        raise ValueError("evidence input exceeds 4 MiB")

    def unique(pairs):
        result = {}
        for key, value in pairs:
            if key in result:
                raise ValueError("duplicate JSON key: " + key)
            result[key] = value
        return result

    return json.loads(path.read_text(), object_pairs_hook=unique)


def valid_subject(subject):
    if not isinstance(subject, dict) or set(subject) != {"source_commit", "artifacts"}:
        raise ValueError("subject must contain source_commit and artifacts")
    if not isinstance(subject["source_commit"], str) or not re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", subject["source_commit"]):
        raise ValueError("source_commit must be a full Git object ID")
    artifacts = subject["artifacts"]
    if not isinstance(artifacts, dict) or set(artifacts) != ARTIFACTS:
        raise ValueError("subject must identify runtime, guest kernel/rootfs, Firecracker and Jailer")
    if any(not isinstance(value, str) or not re.fullmatch(r"[0-9a-f]{64}", value) for value in artifacts.values()):
        raise ValueError("artifact identities must be lowercase SHA-256 digests")


def evaluate(evidence, manifest, profile, max_age_hours=24, now=None):
    """Return a fail-closed verdict; callers never infer success from exit 0 alone."""
    errors = []
    try:
        if profile not in PROFILES or not 0 < max_age_hours <= 24 * 365:
            raise ValueError("invalid qualification profile or freshness window")
        valid_subject(manifest)
        if not isinstance(evidence, dict) or evidence.get("schema_version") != 1:
            raise ValueError("unsupported qualification evidence schema")
        if evidence.get("profile") != profile:
            raise ValueError("evidence profile differs from the required profile")
        valid_subject(evidence.get("subject"))
        if evidence["subject"] != manifest:
            raise ValueError("evidence source or artifact hashes differ from the release manifest")
        observed = datetime.datetime.fromisoformat(evidence["observed_at"].replace("Z", "+00:00"))
        if observed.utcoffset() is None:
            raise ValueError("evidence timestamp must include a timezone")
        now = now or datetime.datetime.now(datetime.timezone.utc)
        age = (now - observed).total_seconds()
        if age < -300 or age > max_age_hours * 3600:
            raise ValueError("evidence is stale or dated in the future")
        for section, required in (("host", ("kernel", "architecture", "profile")),
                                  ("tools", ("firecracker", "jailer"))):
            details = evidence.get(section)
            if not isinstance(details, dict) or any(not isinstance(details.get(key), str) or not details[key].strip() for key in required):
                raise ValueError("missing " + section + " identity")
        checks = evidence.get("checks")
        if not isinstance(checks, list) or not checks or len(checks) > 256:
            raise ValueError("missing or oversized qualification checks")
        indexed = {}
        for check in checks:
            if not isinstance(check, dict) or not isinstance(check.get("name"), str) or check["name"] in indexed:
                raise ValueError("malformed or duplicate qualification check")
            indexed[check["name"]] = check
            if check.get("status") != "PASSED":
                errors.append("check did not pass: " + check["name"])
        for name in PROFILES[profile]:
            check = indexed.get(name)
            if check is None:
                errors.append("missing required check: " + name)
            elif not isinstance(check.get("evidence"), str) or not check["evidence"].strip():
                errors.append("missing evidence reference: " + name)
    except (KeyError, TypeError, ValueError, AttributeError, OverflowError) as error:
        errors.append(str(error))
    return {"schema_version": 1, "status": "FAILED" if errors else "QUALIFIED",
            "profile": profile, "required_checks": list(PROFILES.get(profile, ())), "errors": errors}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--evidence", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument("--profile", choices=PROFILES, required=True)
    parser.add_argument("--max-age-hours", type=float, default=24)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--source-commit", help="require this exact source revision in addition to the approved manifest")
    parser.add_argument("--runtime-binary", type=Path, help="hash the actual release runtime before evaluating")
    args = parser.parse_args()
    try:
        manifest = load_json(args.manifest)
        valid_subject(manifest)
        if args.source_commit and manifest["source_commit"] != args.source_commit:
            raise ValueError("release manifest source differs from the source being verified")
        if args.runtime_binary:
            with args.runtime_binary.open("rb") as runtime:
                if hashlib.file_digest(runtime, "sha256").hexdigest() != manifest["artifacts"]["runtime"]:
                    raise ValueError("release runtime bytes differ from the approved manifest")
        result = evaluate(load_json(args.evidence), manifest, args.profile, args.max_age_hours)
        result["input_sha256"] = {name: hashlib.sha256(path.read_bytes()).hexdigest()
                                  for name, path in (("evidence", args.evidence), ("manifest", args.manifest))}
    except (OSError, ValueError, TypeError) as error:
        result = {"schema_version": 1, "status": "FAILED", "errors": [str(error)]}
    text = json.dumps(result, indent=2) + "\n"
    if args.output:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(text)
    print(text, end="")
    return 0 if result["status"] == "QUALIFIED" else 1


if __name__ == "__main__":
    raise SystemExit(main())
