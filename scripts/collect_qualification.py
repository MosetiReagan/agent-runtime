#!/usr/bin/env python3
"""Collect honest, bounded M0 evidence without running a test suite or booting a VM.

This executes doctor, artifact integrity verification when requested, the
Firecracker preflight, and a bounded scratch filesystem probe. It changes no
host service, firewall, permissions or namespace. Nonzero prerequisites remain
BLOCKED; collection success is not milestone acceptance.
"""
import argparse
import datetime
import hashlib
import json
import os
import pathlib
import subprocess
import sys

REPO = pathlib.Path(__file__).resolve().parents[1]
MAX_CAPTURE = 256 * 1024


def execute(argv, timeout=30):
    # Spool output rather than buffer it in RAM, then cap evidence capture.
    # Spool disk usage is not hard-bounded; only trusted local commands run.
    import tempfile
    with tempfile.TemporaryFile() as stdout, tempfile.TemporaryFile() as stderr:
        try:
            p = subprocess.run(argv, cwd=REPO, stdout=stdout, stderr=stderr, timeout=timeout)
            code, error = p.returncode, None
        except (OSError, subprocess.TimeoutExpired) as exc:
            code, error = None, str(exc)
        result = {"argv": argv, "exit_code": code}
        for name, source in (("stdout", stdout), ("stderr", stderr)):
            source.seek(0, os.SEEK_END)
            size = source.tell()
            source.seek(0)
            result[name] = source.read(MAX_CAPTURE).decode(errors="replace")
            result[name + "_truncated"] = size > MAX_CAPTURE
        if error:
            result["error"] = error
        return result


def classify_result(result, expected=(0,)):
    return "VERIFIED" if result.get("exit_code") in expected else "BLOCKED"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", required=True, help="new private evidence directory; must not exist")
    parser.add_argument("--binary", default=str(REPO / "bin/agent-runtime"))
    parser.add_argument("--storage-path", default=str(REPO))
    parser.add_argument("--manifest")
    args = parser.parse_args()
    out = pathlib.Path(args.output).resolve()
    out.mkdir(mode=0o700, parents=False, exist_ok=False)
    checks = {}
    checks["doctor"] = execute([args.binary, "doctor", "--json", "--storage-path", args.storage_path])
    checks["firecracker_preflight"] = execute([sys.executable, str(REPO / "scripts/firecracker_proof.py"), "--output", str(out / "firecracker-preflight.json")])
    checks["storage"] = execute([sys.executable, str(REPO / "scripts/storage_probe.py"), "--directory", args.storage_path])
    if args.manifest:
        checks["artifacts"] = execute([args.binary, "artifacts", "verify", "--manifest", str(pathlib.Path(args.manifest).resolve()), "--json"], timeout=300)
    for name, result in checks.items():
        path = out / (name + ".json")
        path.write_text(json.dumps(result, indent=2) + "\n")
        path.chmod(0o600)
    hashes = {p.name: hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(out.iterdir()) if p.is_file()}
    report = {
        "schema_version": 1,
        "observed_at": datetime.datetime.now(datetime.timezone.utc).isoformat(),
        "milestone_0": "BLOCKED_INFRASTRUCTURE",
        "guest_boot": "BLOCKED_INFRASTRUCTURE",
        "network_isolation": "BLOCKED_INFRASTRUCTURE",
        "test_execution": "DEFERRED_BY_USER",
        "preflight": {name: classify_result(value) for name, value in checks.items()},
        "evidence_sha256": hashes,
        "note": "Local file hashes detect changes against this index; they do not authenticate evidence origin. Actual guest acceptance is separate.",
    }
    (out / "index.json").write_text(json.dumps(report, indent=2) + "\n")
    (out / "index.json").chmod(0o600)
    print(json.dumps(report, indent=2))
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
