#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:-$(cat VERSION)}
[[ $# -le 1 && "$version" =~ ^0\.[0-9]+\.[0-9]+(-[A-Za-z0-9]+([.-][A-Za-z0-9]+)*)?$ ]] || exit 2
mkdir -p bin
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
revision=$(git rev-parse HEAD)
dirty=false
[[ -z $(git status --porcelain) ]] || dirty=true
for name in cli runtime host-agent guest-agent control-plane; do
  output=$name
  [[ "$name" != cli ]] || output=runstead
  go build -trimpath -buildvcs=false \
    -ldflags="-s -w -X github.com/MosetiReagan/runstead/pkg/api.Version=$version -X github.com/MosetiReagan/runstead/pkg/api.SourceCommit=$revision -X github.com/MosetiReagan/runstead/pkg/api.SourceDirty=$dirty" \
    -o "bin/$output" "./cmd/$name"
done
# Keep the former CLI name usable by existing operator scripts.
cp -- bin/runstead bin/agent-runtime
go_root=$(go env GOROOT)
{
  printf 'Go toolchain %s\n' "$(go env GOVERSION)"
  for file in "$go_root/LICENSE" "$go_root/PATENTS"; do
    printf '\n%s\n\n' "${file#"$go_root/"}"
    cat -- "$file"
  done
  find "$go_root/src/vendor" -type f \( -name LICENSE -o -name NOTICE -o -name PATENTS \) -print0 |
    LC_ALL=C sort -z |
    while IFS= read -r -d '' file; do
      printf '\n%s\n\n' "${file#"$go_root/"}"
      cat -- "$file"
    done
  go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/... |
    LC_ALL=C sort -u |
    while read -r module module_version module_directory; do
      [[ -n "$module" ]] || continue
      [[ -d "$module_directory" ]] || { echo "missing dependency sources for notices: $module" >&2; exit 1; }
      find "$module_directory" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'NOTICE*' -o -iname 'COPYING*' -o -name PATENTS \) -print0 |
        LC_ALL=C sort -z |
        while IFS= read -r -d '' file; do
          printf '\n%s@%s/%s\n\n' "$module" "$module_version" "${file##*/}"
          cat -- "$file"
        done
    done
} > bin/GO-NOTICES
