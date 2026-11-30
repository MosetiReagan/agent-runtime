#!/usr/bin/env bash
# Atomically selects authenticated runtime binaries on an operator-owned host.
set -euo pipefail
umask 077

usage() {
  printf '%s\n' \
    'usage: bash scripts/upgrade.sh install VERSION ARCHIVE MANIFEST SIGNATURE KEYRING [PREFIX]' \
    '       bash scripts/upgrade.sh rollback VERSION [PREFIX]' >&2
  exit 2
}

operation=${1:-}
version=${2:-}
[[ "$version" =~ ^0\.[0-9]+\.[0-9]+(-[A-Za-z0-9]+([.-][A-Za-z0-9]+)*)?$ ]] || usage
case "$operation" in
  install) [[ $# == 6 || $# == 7 ]] || usage; prefix=${7:-/opt/agent-runtime} ;;
  rollback) [[ $# == 2 || $# == 3 ]] || usage; prefix=${3:-/opt/agent-runtime} ;;
  *) usage ;;
esac
[[ "$EUID" == 0 && "$prefix" = /* && "$prefix" != / && "$(realpath -m -- "$prefix")" == "$prefix" ]] || {
  echo 'activation requires root and a protected absolute prefix' >&2
  exit 1
}

check_directory() {
  local path=$1 owner mode
  while true; do
    [[ -d "$path" && ! -L "$path" ]] || return 1
    read -r owner mode < <(stat -Lc '%u %a' -- "$path")
    [[ "$owner" == 0 ]] && (( (8#$mode & 0022) == 0 )) || return 1
    [[ "$path" != / ]] || return 0
    path=$(dirname -- "$path")
  done
}

check_directory "$(dirname -- "$prefix")" || { echo 'untrusted activation parent' >&2; exit 1; }
for directory in "$prefix" "$prefix/releases"; do
  if [[ -e "$directory" || -L "$directory" ]]; then
    check_directory "$directory" || { echo 'untrusted release directory' >&2; exit 1; }
  else
    mkdir -m 0755 -- "$directory"
  fi
done
exec 9>"$prefix/.activate.lock"
flock -x 9
[[ ! -e "$prefix/current" || -L "$prefix/current" ]] || { echo 'current must be a symlink' >&2; exit 1; }
scratch=$(mktemp -d "$prefix/.activation-XXXXXX")
trap 'rm -rf -- "$scratch"' EXIT

release="$prefix/releases/$version"
if [[ "$operation" == install ]]; then
  archive=$3
  manifest=$4
  signature=$5
  keyring=$6
  for input in "$archive" "$manifest" "$signature" "$keyring"; do
    [[ -f "$input" ]] || { echo 'required input is not a regular file' >&2; exit 1; }
  done
  keyring=$(realpath -e -- "$keyring")
  check_directory "$(dirname -- "$keyring")" || { echo 'untrusted keyring directory' >&2; exit 1; }
  read -r key_owner key_mode < <(stat -Lc '%u %a' -- "$keyring")
  [[ "$key_owner" == 0 ]] && (( (8#$key_mode & 0022) == 0 )) || {
    echo 'verification keyring must be protected and root-owned' >&2
    exit 1
  }
  name="runstead-$version-linux-amd64.tar.gz"
  cp -- "$archive" "$scratch/$name"
  cp -- "$manifest" "$scratch/SHA256SUMS"
  cp -- "$signature" "$scratch/signature"
  cp -- "$keyring" "$scratch/trust.gpg"
  gpgv --keyring "$scratch/trust.gpg" "$scratch/signature" "$scratch/SHA256SUMS"
  digest=$(awk -v name="$name" '$2 == name && NF == 2 { print $1 }' "$scratch/SHA256SUMS")
  [[ "$digest" =~ ^[0-9a-f]{64}$ ]] || { echo 'archive digest missing or duplicated' >&2; exit 1; }
  (
    cd "$scratch"
    printf '%s  %s\n' "$digest" "$name" | sha256sum --check --status
  )

  if [[ -e "$release" || -L "$release" ]]; then
    check_directory "$release" && [[ "$(cat "$release/archive.sha256")" == "$digest" ]] || {
      echo 'version already exists with a different archive digest' >&2
      exit 1
    }
  else
    install -d -m 0755 "$scratch/release/bin"
    (
      cd "$scratch/release"
      for binary in runstead agent-runtime host-agent guest-agent runtime control-plane; do
        tar -xOzf "../$name" --occurrence=1 -- "bin/$binary" > "bin/$binary"
        [[ -s "bin/$binary" ]]
        chmod 0755 "bin/$binary"
      done
      printf '%s\n' "$digest" > archive.sha256
      sha256sum bin/runstead bin/agent-runtime bin/host-agent bin/guest-agent bin/runtime bin/control-plane > binaries.sha256
    )
    sync -f "$scratch/release"
    mv -T -- "$scratch/release" "$release"
    sync -f "$prefix/releases"
  fi
fi

check_directory "$release" || { echo 'requested release not installed' >&2; exit 1; }
(
  cd "$release"
  sha256sum --check --status binaries.sha256
)
ln -s "releases/$version" "$scratch/current"
mv -Tf -- "$scratch/current" "$prefix/current"
sync -f "$prefix"
printf 'Selected %s in %s\n' "$version" "$prefix/current"
