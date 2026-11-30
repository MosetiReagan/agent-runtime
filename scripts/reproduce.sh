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
bundle="runstead-$version-linux-amd64"
for checkout_umask in 022 077; do
  checkout="$checking/$checkout_umask"
  (
    umask "$checkout_umask"
    git clone --quiet --shared "$root" "$checkout"
    cd "$checkout"
    git checkout --quiet --detach "$revision"
    env -u RUNSTEAD_SIGNING_KEY -u AGENT_RUNTIME_SIGNING_KEY RUNSTEAD_ALLOW_UNSIGNED=1 bash scripts/release.sh "$version"
  )
done
first="$checking/022/.artifacts/$bundle"
second="$checking/077/.artifacts/$bundle"
for file in "$bundle.tar.gz" "$bundle.spdx.json" "$bundle.buildinfo.txt" SHA256SUMS; do
  cmp "$first/$file" "$second/$file"
done
printf 'Reproduced %s from %s with checkout umasks 022 and 077\n' "$bundle" "$revision"
cat "$first/SHA256SUMS"
