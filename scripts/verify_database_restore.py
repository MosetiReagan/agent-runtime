#!/usr/bin/env python3
"""Exercise logical disaster recovery using two disposable, private databases."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import tempfile
import time


ROOT = Path(__file__).resolve().parents[1]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    env = {key: value for key, value in os.environ.items() if not key.startswith("PG")}
    candidates = sorted(Path("/usr/lib/postgresql").glob("*/bin/initdb"), key=lambda path: int(path.parents[1].name), reverse=True)
    if candidates:
        env["PATH"] = str(candidates[0].parent) + os.pathsep + env["PATH"]
    if os.geteuid() == 0 or any(not shutil.which(tool, path=env["PATH"]) for tool in ("initdb", "pg_ctl", "pg_dump", "pg_restore", "psql")):
        print("BLOCKED. PostgreSQL client/server tools and an unprivileged identity are required.")
        return 77
    began = time.monotonic()

    def run(*command, **options):
        return subprocess.run(command, cwd=ROOT, env=env, check=True, timeout=options.pop("timeout", 180), **options)

    with tempfile.TemporaryDirectory(prefix="runstead-restore-") as tmp:
        work = Path(tmp)
        source, target = "drill-source", "drill-target"
        services = work / "services"
        services.write_text(f"[{source}]\nhost={work}\ndbname=source\n[{target}]\nhost={work}\ndbname=target\n")
        env.update(PGSERVICEFILE=str(services), RUNTIME_TEST_PG_SERVICE=source)
        data = work / "cluster"
        run("initdb", "-D", data, "-A", "trust", "--no-locale", "-E", "UTF8", stdout=subprocess.DEVNULL)
        run("pg_ctl", "-D", data, "-l", work / "postgres.log", "-o", f"-k {shlex.quote(tmp)} -h ''", "-w", "start")
        try:
            run("createdb", "-h", work, "source")
            run("createdb", "-h", work, "target")
            run("bash", "scripts/migrate.sh", "apply", source, stdout=subprocess.DEVNULL)
            run("go", "test", "-race", "-count=1", "-tags", "integration", "./tests/integration", "-run", "^TestHostedDatabase$", "-v")

            def snapshot(service):
                base = ["psql", "--no-psqlrc", "--no-password", "--tuples-only", "--no-align", "--dbname", "service=" + service]
                tables = json.loads(run(*base, "-c", "SELECT json_agg(tablename ORDER BY tablename) FROM pg_tables WHERE schemaname='public';", capture_output=True, text=True).stdout)
                digest = hashlib.sha256()
                for table in tables:
                    # Names come exclusively from this drill's committed migrations.
                    if not table.replace("_", "").isalnum():
                        raise ValueError("unexpected table name")
                    rows = run(*base, "-c", 'SELECT COALESCE(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text),\'[]\'::jsonb) FROM public."' + table + '" t;', capture_output=True).stdout
                    digest.update(table.encode() + b"\0" + rows)
                return digest.hexdigest()

            before = snapshot(source)
            backup = work / "backup"
            run("python3", "scripts/database_backup.py", "backup", source, backup, stdout=subprocess.DEVNULL)
            corrupted = work / "corrupted"
            shutil.copytree(backup, corrupted)
            with (corrupted / "database.dump").open("ab") as output:
                output.write(b"tampered")
            rejected = subprocess.run(["python3", "scripts/database_backup.py", "restore", target, str(corrupted), "--confirm-isolated"],
                                      cwd=ROOT, env=env, capture_output=True, text=True, timeout=30)
            if rejected.returncode == 0 or "SHA-256 mismatch" not in rejected.stderr:
                raise RuntimeError("corrupted backup was not rejected")
            restore_started = time.monotonic()
            run("python3", "scripts/database_backup.py", "restore", target, backup, "--confirm-isolated", stdout=subprocess.DEVNULL)
            restored_seconds = time.monotonic() - restore_started
            if snapshot(target) != before:
                raise RuntimeError("restored data differs from the source, including authorizations, leases, audit and outbox")
            run("bash", "scripts/migrate.sh", "apply", target, stdout=subprocess.DEVNULL)
            env.update(RUNTIME_TEST_PG_SERVICE=target, RUNTIME_TEST_RESTORE="1")
            run("go", "test", "-race", "-count=1", "-tags", "integration", "./tests/integration", "-run", "^TestHostedRestoredDatabase$", "-v")
            overwrite = subprocess.run(["python3", "scripts/database_backup.py", "restore", target, str(backup), "--confirm-isolated"],
                                       cwd=ROOT, env=env, capture_output=True, text=True, timeout=30)
            if overwrite.returncode == 0 or "refusing to overwrite" not in overwrite.stderr:
                raise RuntimeError("nonempty restore destination was not protected")
            report = {"status": "PASSED", "scope": "disposable logical restore drill", "source_snapshot_sha256": before,
                      "restore_seconds": round(restored_seconds, 3), "total_seconds": round(time.monotonic() - began, 3),
                      "checks": ["tamper-rejected", "all-table-content-equality", "migration-digests", "authorization-revocation",
                                 "fencing-state", "billing-outbox-retained", "nonempty-target-protected"],
                      "production_rto": "NOT_MEASURED", "independent_operator": "NOT_RUN"}
            if args.output:
                args.output.parent.mkdir(parents=True, exist_ok=True)
                args.output.write_text(json.dumps(report, indent=2) + "\n")
            print(json.dumps(report, indent=2))
        finally:
            run("pg_ctl", "-D", data, "-m", "fast", "-w", "stop")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
