#!/usr/bin/env bash
set -euo pipefail
umask 022
cd "$(dirname "$0")/.."

format=${1:-}
version=${2:-}
output=${3:-.artifacts/packages}
if [[ $# -lt 2 || $# -gt 3 || ! "$format" =~ ^(deb|rpm)$ ||
      ! "$version" =~ ^0\.[0-9]+\.[0-9]+(-[A-Za-z0-9]+([.-][A-Za-z0-9]+)*)?$ ]]; then
  echo 'usage: bash scripts/package.sh deb|rpm 0.MINOR.PATCH[-PRERELEASE] [OUTPUT_DIRECTORY]' >&2
  exit 2
fi

maintainer=${RUNSTEAD_PACKAGE_MAINTAINER:-'Runstead Contributors <noreply@github.com>'}
maintainer_pattern='^[^<>]+ <[^[:space:]<>]+@[^[:space:]<>]+>$'
[[ ${#maintainer} -le 256 && "$maintainer" != *$'\n'* && "$maintainer" != *$'\r'* && "$maintainer" != *%* && "$maintainer" =~ $maintainer_pattern ]] || {
 echo 'RUNSTEAD_PACKAGE_MAINTAINER must be a single name/email field without RPM macros' >&2; exit 2;
}
if [[ "$version" != *-* && -z ${RUNSTEAD_PACKAGE_MAINTAINER:-} ]]; then
 echo 'Stable packages require an explicitly verified RUNSTEAD_PACKAGE_MAINTAINER contact' >&2; exit 2
fi

if [[ "$format" == deb ]]; then
  command -v dpkg-deb >/dev/null
else
  command -v rpmbuild >/dev/null
fi
export SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-$(git show -s --format=%ct HEAD)}
[[ "$SOURCE_DATE_EPOCH" =~ ^[0-9]+$ ]] || exit 2
bash scripts/build.sh "$version"
mkdir -p "$output"
output=$(cd "$output" && pwd -P)
staging=$(mktemp -d "$output/.package-XXXXXX")
trap 'rm -rf -- "$staging"' EXIT
root="$staging/root"
install -d "$root/usr/bin" "$root/usr/lib/agent-runtime" "$root/usr/lib/systemd/system" "$root/usr/lib/sysusers.d" \
  "$root/usr/share/doc/agent-runtime/examples" "$root/usr/share/doc/agent-runtime/migrations"
install -m 0755 bin/runstead "$root/usr/bin/runstead"
install -m 0755 bin/agent-runtime "$root/usr/bin/agent-runtime"
install -m 0755 scripts/{migrate,upgrade}.sh "$root/usr/lib/agent-runtime/"
install -m 0755 scripts/database_backup.py "$root/usr/lib/agent-runtime/"
for binary in host-agent guest-agent runtime control-plane; do
  install -m 0755 "bin/$binary" "$root/usr/lib/agent-runtime/$binary"
done
install -m 0644 deployments/systemd/agent-runtime-{host,api,control-plane}.service "$root/usr/lib/systemd/system/"
install -m 0644 deployments/systemd/agent-runtime.conf "$root/usr/lib/sysusers.d/"
install -m 0644 deployments/systemd/agent-runtime-guest.service configs/*.json "$root/usr/share/doc/agent-runtime/examples/"
install -d "$root/usr/share/doc/agent-runtime/examples/profiles"
install -m 0644 deployments/systemd/profiles/* "$root/usr/share/doc/agent-runtime/examples/profiles/"
install -m 0644 scripts/build_guest_rootfs.sh "$root/usr/share/doc/agent-runtime/examples/"
install -m 0644 control-plane/migrations/*.sql "$root/usr/share/doc/agent-runtime/migrations/"
install -m 0644 LICENSE NOTICE README.md "$root/usr/share/doc/agent-runtime/"
install -m 0644 bin/GO-NOTICES "$root/usr/share/doc/agent-runtime/"

if [[ "$format" == deb ]]; then
  deb_version=$version
  if [[ "$version" == *-* ]]; then
    deb_version="${version%%-*}~${version#*-}"
  fi
  name="runstead_${deb_version}_amd64.deb"
  install -d "$root/DEBIAN"
  cat > "$root/DEBIAN/control" <<CONTROL
Package: runstead
Provides: agent-runtime
Conflicts: agent-runtime
Replaces: agent-runtime
Version: $deb_version
Architecture: amd64
Depends: systemd (>= 254)
Section: admin
Priority: optional
Maintainer: $maintainer
Homepage: https://github.com/MosetiReagan/runstead
Recommends: iproute2, nftables, conntrack
Suggests: postgresql-client
Description: Runstead experimental Firecracker microVM runtime
 Local runtime, host and guest agents, and optional PostgreSQL control plane.
 Firecracker, Jailer, a compatible kernel, and a trusted image are supplied by the operator.
CONTROL
  cat > "$root/DEBIAN/postinst" <<'POSTINST'
#!/bin/sh
set -e
if [ "$1" = configure ]; then
 systemd-sysusers /usr/lib/sysusers.d/agent-runtime.conf
 if [ -d /run/systemd/system ]; then systemctl daemon-reload || :; fi
fi
POSTINST
  cat > "$root/DEBIAN/prerm" <<'PRERM'
#!/bin/sh
set -e
if [ "$1" = remove ] && [ -d /run/systemd/system ]; then
 systemctl stop agent-runtime-api.service agent-runtime-host.service agent-runtime-control-plane.service || :
fi
PRERM
  cat > "$root/DEBIAN/postrm" <<'POSTRM'
#!/bin/sh
if [ -d /run/systemd/system ]; then systemctl daemon-reload || :; fi
exit 0
POSTRM
  chmod 0755 "$root/DEBIAN/"{postinst,prerm,postrm}
  find "$root" -exec touch -h -d "@$SOURCE_DATE_EPOCH" {} +
  package="$staging/$name"
  dpkg-deb --build --root-owner-group --uniform-compression "$root" "$package"
else
  for dir in BUILD BUILDROOT RPMS SOURCES SPECS SRPMS; do
    mkdir -p "$staging/rpm/$dir"
  done
  tar --sort=name --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner \
    -cf - -C "$root" usr | gzip -n > "$staging/rpm/SOURCES/runstead-files.tar.gz"
  numeric_version=${version%%-*}
  rpm_release=1
  if [[ "$version" == *-* ]]; then
    rpm_release="0.${version#*-}"
    rpm_release=${rpm_release//-/.}
  fi
  rpmbuild -bb --target x86_64 --define "_topdir $staging/rpm" \
    --define "runtime_maintainer $maintainer" --define "runtime_version $numeric_version" --define "runtime_release $rpm_release" \
    deployments/packages/runstead.spec
  name="runstead-$numeric_version-$rpm_release.x86_64.rpm"
  package="$staging/rpm/RPMS/x86_64/$name"
fi
ln -- "$package" "$output/$name"
printf 'Package built at %s/%s\n' "$output" "$name"
