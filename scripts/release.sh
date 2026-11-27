#!/usr/bin/env bash
set -euo pipefail
umask 022
cd "$(dirname "$0")/.."

version=${1:-}
[[ $# == 1 && "$version" =~ ^0\.[0-9]+\.[0-9]+(-[A-Za-z0-9]+([.-][A-Za-z0-9]+)*)?$ ]] || {
  echo 'usage: bash scripts/release.sh 0.MINOR.PATCH[-PRERELEASE]' >&2
  exit 2
}
[[ -z $(git status --porcelain) ]] || { echo 'clean Git checkout required' >&2; exit 1; }
export SOURCE_DATE_EPOCH=$(git show -s --format=%ct HEAD)
bash scripts/build.sh "$version"
mkdir -p .artifacts
name="agent-runtime-$version-linux-amd64"
output=".artifacts/$name"
[[ ! -e "$output" && ! -L "$output" ]] || { echo 'artifact already exists' >&2; exit 1; }
stage=$(mktemp -d .artifacts/.release-XXXXXX)
trap 'rm -rf -- "$stage"' EXIT
binaries=(bin/agent-runtime bin/host-agent bin/guest-agent bin/runtime bin/control-plane)
tar --sort=name --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner \
  -cf - "${binaries[@]}" LICENSE README.md deployments configs docs control-plane/migrations scripts/{migrate,upgrade}.sh scripts/qualify_runtime.py sdk/python/pyproject.toml sdk/python/agent_runtime/__init__.py | gzip -n > "$stage/$name.tar.gz"
python3 scripts/sbom.py "$stage/$name.tar.gz" "$version" "$stage/$name.spdx.json" "${binaries[@]}"
go version -m bin/host-agent > "$stage/$name.buildinfo.txt"
(
  cd "$stage"
  sha256sum "$name.tar.gz" "$name.spdx.json" "$name.buildinfo.txt" > SHA256SUMS
  if [[ -n "${AGENT_RUNTIME_SIGNING_KEY:-}" ]]; then
    gpg --batch --armor --local-user "$AGENT_RUNTIME_SIGNING_KEY" --detach-sign --output SHA256SUMS.asc SHA256SUMS
  fi
)
mv -T --no-clobber "$stage" "$output"
[[ ! -e "$stage" ]] || { echo 'another build published this version first' >&2; exit 1; }
printf 'Local experimental artifact built in %s\n' "$output"
if [[ ! -f "$output/SHA256SUMS.asc" ]]; then
  printf 'Manifest unsigned. Set AGENT_RUNTIME_SIGNING_KEY to create a detached signature.\n'
fi
