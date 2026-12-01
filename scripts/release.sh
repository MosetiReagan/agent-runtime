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
signing_key=${RUNSTEAD_SIGNING_KEY:-${AGENT_RUNTIME_SIGNING_KEY:-}}
[[ -n "$signing_key" || ${RUNSTEAD_ALLOW_UNSIGNED:-0} == 1 ]] || {
  echo 'RUNSTEAD_SIGNING_KEY is required; explicitly set RUNSTEAD_ALLOW_UNSIGNED=1 only for a local developer artifact.' >&2
  exit 1
}
revision=$(git rev-parse HEAD)
export SOURCE_DATE_EPOCH=$(git show -s --format=%ct "$revision")
bash scripts/build.sh "$version"
mkdir -p .artifacts
name="runstead-$version-linux-amd64"
output=".artifacts/$name"
[[ ! -e "$output" && ! -L "$output" ]] || { echo 'artifact already exists' >&2; exit 1; }
stage=$(mktemp -d .artifacts/.release-XXXXXX)
trap 'rm -rf -- "$stage"' EXIT
binaries=(bin/runstead bin/agent-runtime bin/host-agent bin/guest-agent bin/runtime bin/control-plane)
archive="$stage/$name.tar"
git -c tar.umask=0022 archive --format=tar --output="$archive" "$revision" \
  LICENSE NOTICE README.md CHANGELOG.md CONTRIBUTING.md SECURITY.md VERSION deployments configs docs images \
  control-plane/migrations scripts/{build_guest_rootfs,install,migrate,upgrade}.sh \
  scripts/{build_qualification_guest,collect_qualification,firecracker_proof,guest_vsock_echo,qualify_host,qualify_runtime,qualification,assemble_qualification,database_backup,benchmark_api,benchmark_runtime,storage_probe}.py \
  sdk/python/pyproject.toml sdk/python/LICENSE sdk/python/NOTICE sdk/python/runstead/__init__.py sdk/python/agent_runtime/__init__.py sdk/typescript
tar --append --file="$archive" --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 \
  --numeric-owner --mode=0755 "${binaries[@]}"
tar --append --file="$archive" --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 \
  --numeric-owner --mode=0644 bin/GO-NOTICES
gzip -n "$archive"
python3 scripts/sbom.py "$stage/$name.tar.gz" "$version" "$stage/$name.spdx.json" "${binaries[@]}"
go version -m bin/host-agent > "$stage/$name.buildinfo.txt"
(
  cd "$stage"
  sha256sum "$name.tar.gz" "$name.spdx.json" "$name.buildinfo.txt" > SHA256SUMS
  signing_key=${RUNSTEAD_SIGNING_KEY:-${AGENT_RUNTIME_SIGNING_KEY:-}}
  if [[ -n "$signing_key" ]]; then
    gpg --batch --pinentry-mode loopback --armor --local-user "$signing_key" --detach-sign --output SHA256SUMS.asc SHA256SUMS
  fi
)
mv -T --no-clobber "$stage" "$output"
[[ ! -e "$stage" ]] || { echo 'another build published this version first' >&2; exit 1; }
printf 'Release artifact built in %s\n' "$output"
if [[ ! -f "$output/SHA256SUMS.asc" ]]; then
  printf 'Manifest unsigned. Set RUNSTEAD_SIGNING_KEY to create a detached signature.\n'
fi
