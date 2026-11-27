#!/usr/bin/env bash
# Builds local unsigned development artifacts; refuses a stable release claim.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
version=${1:-}
[[ "$version" =~ ^0\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$ ]] || { echo 'experimental 0.x.y version required' >&2; exit 2; }
[[ -z $(git status --porcelain) ]] || { echo 'clean Git checkout required' >&2; exit 1; }
export SOURCE_DATE_EPOCH
SOURCE_DATE_EPOCH=$(git show -s --format=%ct HEAD)
bash scripts/build.sh
mkdir -p .artifacts
out=".artifacts/agent-runtime-$version-linux-amd64.tar.gz"
[[ ! -e "$out" ]] || { echo 'artifact already exists' >&2; exit 1; }
tar --sort=name --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner -cf - bin LICENSE README.md deployments configs docs | gzip -n > "$out"
sha256sum "$out" > "$out.sha256"
go version -m bin/host-agent > "$out.buildinfo.txt"
printf 'UNSIGNED, UNQUALIFIED development artifact: %s\n' "$out"
printf 'SBOM generation, signing, dependency audit and release approval remain required.\n'
