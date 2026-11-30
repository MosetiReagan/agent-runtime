#!/usr/bin/env bash
# Explicit operator-invoked experimental installation. Does not start services,
# change networking or provision dependencies. Do not run on production yet.
set -euo pipefail
umask 077
prefix=/usr/local
while (($#)); do
 case "$1" in
 --prefix) [[ $# -ge 2 ]] || exit 2; prefix=$2; shift 2;;
 --help) echo 'usage: install.sh [--prefix /usr/local]'; exit 0;;
 *) exit 2;;
 esac
done
[[ "$prefix" == /* && "$prefix" != / && "$prefix" != *..* ]] || { echo 'safe absolute prefix required' >&2; exit 2; }
cd "$(dirname "$0")/.."
for binary in runstead agent-runtime host-agent guest-agent runtime control-plane; do
 [[ -f "bin/$binary" && ! -L "bin/$binary" ]] || { echo "missing built binary: $binary" >&2; exit 1; }
done
install -d -m 0755 "$prefix/bin" "$prefix/lib/agent-runtime"
install -m 0755 bin/runstead "$prefix/bin/runstead"
install -m 0755 bin/agent-runtime "$prefix/bin/agent-runtime"
for binary in host-agent guest-agent runtime control-plane; do install -m 0755 "bin/$binary" "$prefix/lib/agent-runtime/$binary"; done
printf 'Installed experimental binaries under %s. No services/network changes applied.\n' "$prefix"
printf 'Systemd example paths must be adjusted to the selected prefix. Configure protected keys/artifacts manually.\n'
