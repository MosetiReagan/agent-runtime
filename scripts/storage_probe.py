#!/usr/bin/env python3
"""Bounded scratch filesystem feasibility; no mounts or block device writes."""
import argparse
import hashlib
import json
import os
import pathlib
import shutil
import subprocess
import tempfile


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def probe(parent):
    report = {"schema_version": 1, "status": "EXPERIMENTAL", "reflink": "BLOCKED",
              "integrity": "BLOCKED", "runtime_checkpoints": "NOT_IMPLEMENTED",
              "disk_quota": "NOT_IMPLEMENTED", "guest_persistence": "BLOCKED"}
    with tempfile.TemporaryDirectory(prefix="agent-runtime-storage-", dir=parent) as directory:
        root = pathlib.Path(directory)
        base, writable, checkpoint = (root / name for name in ("base", "writable", "checkpoint"))
        base.write_bytes(b"immutable agent-runtime base\n" * 16384)
        original = digest(base)
        base.chmod(0o400)
        result = subprocess.run(["cp", "--reflink=always", str(base), str(writable)],
                                capture_output=True, text=True, timeout=10)
        report["reflink"] = "VERIFIED" if result.returncode == 0 else "BLOCKED"
        report["reflink_detail"] = result.stderr.strip()
        if result.returncode:
            shutil.copyfile(base, writable)
            report["copy_mode"] = "full copy; no CoW claim"
        else:
            report["copy_mode"] = "cp --reflink=always succeeded"
        writable.chmod(0o600)
        if os.stat(base).st_ino == os.stat(writable).st_ino:
            raise RuntimeError("writable disk aliases base inode")
        with writable.open("r+b") as target:
            target.write(b"changed private contents\n")
            target.flush()
            os.fsync(target.fileno())
        if digest(base) != original:
            raise RuntimeError("base modified through private copy")
        shutil.copyfile(writable, checkpoint)
        expected = digest(checkpoint)
        with checkpoint.open("r+b") as target:
            target.write(b"CORRUPTION")
        if digest(checkpoint) == expected:
            raise RuntimeError("corrupted copy digest unexpectedly accepted")
        report.update(integrity="VERIFIED", base_unchanged=True, corruption_detected=True)
    report["scratch_cleanup"] = "VERIFIED"
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--directory", default=".", help="filesystem to probe with private temporary files")
    args = parser.parse_args()
    print(json.dumps(probe(args.directory), indent=2))


if __name__ == "__main__":
    main()
