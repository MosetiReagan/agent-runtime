#!/usr/bin/env bash
set -euo pipefail
umask 077
script_dir=$(cd "$(dirname "$0")" && pwd -P)
default_directory="$script_dir/../control-plane/migrations"
if [[ ! -d "$default_directory" ]]; then
  default_directory="$script_dir/../../share/doc/agent-runtime/migrations"
fi

action=${1:-}
service=${2:-}
directory=${3:-$default_directory}
if [[ $# -lt 2 || $# -gt 3 || ! "$action" =~ ^(plan|apply)$ ||
      ! "$service" =~ ^[a-z0-9][a-z0-9-]{0,63}$ ]]; then
  echo 'usage: bash scripts/migrate.sh plan|apply LIBPQ_SERVICE [MIGRATIONS_DIRECTORY]' >&2
  exit 2
fi
directory=$(cd "$directory" && pwd -P)
staging=$(mktemp -d)
trap 'rm -rf -- "$staging"' EXIT
batch="$staging/apply.sql"
cat > "$batch" <<'SQL'
SELECT pg_advisory_lock(1836084355, 1935320673);
CREATE TABLE IF NOT EXISTS schema_migrations(version bigint PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now());
ALTER TABLE schema_migrations ADD COLUMN IF NOT EXISTS sha256 text;
SQL
shopt -s nullglob
migrations=("$directory"/*.sql)
(( ${#migrations[@]} > 0 )) || { echo 'no migration files found' >&2; exit 1; }
mapfile -d '' migrations < <(printf '%s\0' "${migrations[@]}" | sort -z -V)
previous=0
for path in "${migrations[@]}"; do
  file=${path##*/}
  [[ "$file" =~ ^([0-9]{3,9})_[a-z0-9_]+\.sql$ ]] || { echo "invalid migration name: $file" >&2; exit 1; }
  version=$((10#${BASH_REMATCH[1]}))
  (( version > previous )) || { echo 'versions must be strictly increasing' >&2; exit 1; }
  previous=$version
  [[ -f "$path" && ! -L "$path" ]]
  cp -- "$path" "$staging/migration-$version.sql"
  read -r hash _ < <(sha256sum "$staging/migration-$version.sql")
  if [[ "$action" == apply ]] && ! grep -Eiq "^[[:space:]]*INSERT[[:space:]]+INTO[[:space:]]+schema_migrations[[:space:]]*\([[:space:]]*version[[:space:]]*\)[[:space:]]+VALUES[[:space:]]*\([[:space:]]*$version[[:space:]]*\)" "$staging/migration-$version.sql"; then
    echo "migration $file must record schema_migrations version $version on its INSERT line" >&2
    exit 1
  fi
  if [[ "$action" == plan ]]; then
    printf '%s  %s\n' "$hash" "$file"
    continue
  fi
  cat >> "$batch" <<SQL
SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$version AND sha256 IS NOT NULL AND sha256<>'$hash') AS changed,
       NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$version) AS pending
\gset
\if :changed
  \echo A previously applied migration has changed: $file
  DO \$migration_error\$
  BEGIN
    RAISE EXCEPTION 'migration digest mismatch: $file';
  END
  \$migration_error\$;
\endif
\if :pending
  \echo Applying $file
  \ir migration-$version.sql
\endif
UPDATE schema_migrations SET sha256=COALESCE(sha256,'$hash') WHERE version=$version;
SQL
done
if [[ "$action" == apply ]]; then
  printf 'SELECT pg_advisory_unlock(1836084355, 1935320673);\n' >> "$batch"
  psql --no-psqlrc --no-password --set ON_ERROR_STOP=1 --file "$batch" "service=$service"
fi
