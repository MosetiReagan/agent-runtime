#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
version=${1:-}
[[ $# == 1 && "$version" =~ ^0\.[0-9]+\.[0-9]+(-[A-Za-z0-9]+([.-][A-Za-z0-9]+)*)?$ ]] || exit 2
[[ -z $(git status --porcelain) ]] || { echo 'clean checkout required' >&2; exit 1; }
root=$(pwd -P)
revision=$(git rev-parse HEAD)
checking=$(mktemp -d)
trap 'rm -rf -- "$checking"' EXIT
bundle="agent-runtime-$version-linux-amd64"
for label in first second; do
  git clone --quiet --shared "$root" "$checking/$label"
  git -C "$checking/$label" checkout --quiet --detach "$revision"
  (
    cd "$checking/$label"
    env -u AGENT_RUNTIME_SIGNING_KEY bash scripts/release.sh "$version"
  )
done
first="$checking/first/.artifacts/$bundle"
second="$checking/second/.artifacts/$bundle"
for file in "$bundle.tar.gz" "$bundle.spdx.json" "$bundle.buildinfo.txt" SHA256SUMS; do
  cmp "$first/$file" "$second/$file"
done
printf 'Reproduced %s from %s\n' "$bundle" "$revision"
cat "$first/SHA256SUMS"
