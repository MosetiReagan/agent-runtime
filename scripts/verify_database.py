#!/usr/bin/env python3
"""Apply and exercise the migrations using a private PostgreSQL cluster."""

import os
from pathlib import Path
import shlex
import shutil
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]
SERVICE = "runtime-verification"


def main():
    env = {key: value for key, value in os.environ.items() if not key.startswith("PG")}
    if not shutil.which("initdb", path=env.get("PATH")):
        candidates = sorted(Path("/usr/lib/postgresql").glob("*/bin/initdb"),
                            key=lambda path: int(path.parents[1].name), reverse=True)
        if candidates:
            env["PATH"] = str(candidates[0].parent) + os.pathsep + env["PATH"]
    if os.geteuid() == 0 or any(not shutil.which(name, path=env.get("PATH"))
                               for name in ("initdb", "pg_ctl", "psql")):
        print("BLOCKED. PostgreSQL 16+ client and server tools and an unprivileged account are required.")
        return 77

    def run(*args, **options):
        return subprocess.run(args, cwd=ROOT, env=env, timeout=options.pop("timeout", 60), **options)

    with tempfile.TemporaryDirectory(prefix="runtime-pg-") as temporary:
        work = Path(temporary)
        data = work / "data"
        database_log = work / "postgres.log"
        service_file = work / "services"
        service_file.write_text(f"[{SERVICE}]\nhost={work}\ndbname=postgres\n", encoding="utf-8")
        env.update(PGSERVICEFILE=str(service_file), RUNTIME_TEST_PG_SERVICE=SERVICE)
        shared = ["-L", env["RUNTIME_TEST_PG_SHARE"]] if env.get("RUNTIME_TEST_PG_SHARE") else []
        run("initdb", "-D", data, "-A", "trust", "--no-locale", "-E", "UTF8", *shared, check=True)
        run("pg_ctl", "-D", data, "-l", database_log, "-o", f"-k {shlex.quote(temporary)} -h ''",
            "-w", "-t", "20", "start", check=True)
        try:
            psql = ("psql", "--no-psqlrc", "--no-password", "--tuples-only", "--no-align", "service=" + SERVICE)
            run(*psql, "-c", "SHOW server_version;", check=True)
            migrations = ROOT / "control-plane/migrations"
            expected = sorted(int(path.name.split("_", 1)[0]) for path in migrations.glob("*.sql"))
            for _ in range(2):
                run("bash", "scripts/migrate.sh", "apply", SERVICE, check=True)
            recorded = run(*psql, "-c", "SELECT version FROM schema_migrations WHERE sha256 IS NOT NULL ORDER BY version;",
                           check=True, text=True, stdout=subprocess.PIPE)
            if [int(line) for line in recorded.stdout.splitlines()] != expected:
                raise RuntimeError("applied migrations differ from the source migration set")
            staged = work / "changed"
            shutil.copytree(migrations, staged)
            with sorted(staged.glob("*.sql"))[0].open("ab") as file:
                file.write(b"\n")
            changed = run("bash", "scripts/migrate.sh", "apply", SERVICE, staged,
                          text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            if changed.returncode == 0 or "migration digest mismatch" not in changed.stdout:
                raise RuntimeError(f"applied digest change was not rejected: {changed.stdout}")
            wrong_version = work / "wrong-version"
            shutil.copytree(migrations, wrong_version)
            first = sorted(wrong_version.glob("*.sql"))[0]
            original = first.read_text()
            first.write_text(original.replace("VALUES(1)", "VALUES(999)"))
            invalid = run("bash", "scripts/migrate.sh", "apply", SERVICE, wrong_version,
                          text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            if invalid.returncode == 0 or "must record schema_migrations version 1" not in invalid.stdout:
                raise RuntimeError("a migration recording the wrong version was not rejected")
            run("go", "test", "-race", "-count=1", "-tags", "integration", "./tests/integration",
                "-run", "^TestHostedDatabase$", "-v", check=True)
        except Exception:
            if database_log.is_file():
                print(database_log.read_text(errors="replace")[-8000:], flush=True)
            raise
        finally:
            run("pg_ctl", "-D", data, "-m", "fast", "-w", "-t", "20", "stop", check=False)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
