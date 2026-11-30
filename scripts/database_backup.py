#!/usr/bin/env python3
"""Back up a PostgreSQL service or restore into a confirmed isolated empty database.

Credentials remain in protected libpq files. This never starts Runstead, enables
scheduling, sends billing events, or changes node fencing. Authenticate the backup
manifest independently before using it for disaster recovery.
"""

import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess


def query(service, sql):
    return subprocess.check_output(["psql", "--no-psqlrc", "--no-password", "--tuples-only", "--no-align",
                                    "--set", "ON_ERROR_STOP=1", "--dbname", "service=" + service, "--command", sql],
                                   text=True, timeout=60).strip()


def tables(service):
    return json.loads(query(service, "SELECT COALESCE(json_agg(tablename ORDER BY tablename),'[]'::json) FROM pg_tables WHERE schemaname='public';"))


def inventory(service):
    counts = {}
    for table in tables(service):
        if not re.fullmatch(r"[a-z_][a-z0-9_]*", table):
            raise ValueError("unexpected table identifier")
        counts[table] = int(query(service, 'SELECT count(*) FROM public."' + table + '";'))
    migrations = json.loads(query(service, "SELECT COALESCE(json_agg(m ORDER BY version),'[]'::json) FROM (SELECT version,sha256 FROM schema_migrations) m;"))
    return {"table_counts": counts, "migrations": migrations}


def digest(path):
    with path.open("rb") as source:
        return hashlib.file_digest(source, "sha256").hexdigest()


def backup(service, directory):
    directory.mkdir(mode=0o700, parents=False, exist_ok=False)
    archive = directory / "database.dump"
    # A custom-format dump is transactionally consistent inside PostgreSQL.
    # Quiescing writers is necessary when comparing the extra inventory snapshot.
    before = inventory(service)
    with archive.open("xb") as output:
        os.chmod(archive, 0o600)
        subprocess.run(["pg_dump", "--no-password", "--format=custom", "--no-owner", "--no-privileges",
                        "--dbname", "service=" + service], stdout=output, check=True, timeout=3600)
        output.flush()
        os.fsync(output.fileno())
    after = inventory(service)
    if before != after:
        raise ValueError("database inventory changed during backup; quiesce writers and retry in a new directory")
    result = {"schema_version": 1, "source_service": service, "observed_at": datetime.datetime.now(datetime.timezone.utc).isoformat(),
              "archive_sha256": digest(archive), "inventory": after, "activation": "OPERATOR_REQUIRED"}
    manifest = directory / "manifest.json"
    with manifest.open("x") as output:
        os.chmod(manifest, 0o600)
        json.dump(result, output, indent=2)
        output.write("\n")
        output.flush()
        os.fsync(output.fileno())
    return result


def restore(service, directory, isolated):
    if not isolated:
        raise ValueError("restore requires --confirm-isolated and an empty target with all Runstead services stopped")
    manifest = json.loads((directory / "manifest.json").read_text())
    if not isinstance(manifest, dict) or manifest.get("schema_version") != 1 or manifest.get("source_service") == service:
        raise ValueError("invalid manifest or source and target service names are identical")
    if digest(directory / "database.dump") != manifest.get("archive_sha256"):
        raise ValueError("backup archive SHA-256 mismatch")
    if tables(service):
        raise ValueError("restore target already contains public tables; refusing to overwrite it")
    subprocess.run(["pg_restore", "--no-password", "--exit-on-error", "--single-transaction", "--no-owner", "--no-privileges",
                    "--dbname", "service=" + service, str(directory / "database.dump")], check=True, timeout=3600)
    recovered = inventory(service)
    if recovered != manifest["inventory"]:
        raise ValueError("restored inventory differs from the backup manifest; leave services stopped")
    return {"status": "RESTORED_ISOLATED", "activation": "OPERATOR_REQUIRED", "inventory": recovered,
            "archive_sha256": manifest["archive_sha256"]}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("backup", "restore"))
    parser.add_argument("service")
    parser.add_argument("directory", type=Path)
    parser.add_argument("--confirm-isolated", action="store_true")
    args = parser.parse_args()
    if not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,63}", args.service):
        parser.error("invalid PostgreSQL service name")
    try:
        result = backup(args.service, args.directory) if args.action == "backup" else restore(args.service, args.directory, args.confirm_isolated)
    except (OSError, ValueError, KeyError, subprocess.SubprocessError) as error:
        parser.exit(1, "Database recovery operation failed: " + str(error) + "\n")
    print(json.dumps(result, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
