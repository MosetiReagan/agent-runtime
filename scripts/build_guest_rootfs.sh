#!/usr/bin/env bash
# Build a trusted ext4 image without mounting filesystems.
# Runs no guest code and changes no host services/network/devices. Dependencies
# must be preinstalled by the authorized operator. No download or sudo occurs.
set -euo pipefail
umask 077

usage() {
  echo 'usage: build_guest_rootfs.sh --root-directory PATH --output PATH --image-version VERSION [--size-mib 512] [--profile diagnostic|base|python|node]' >&2
}

source_root=''
output=''
image_version=''
size_mib=512
profile=diagnostic
while (($#)); do
  case "$1" in
    --root-directory) [[ $# -ge 2 ]] || { usage; exit 2; }; source_root=$2; shift 2 ;;
    --output) [[ $# -ge 2 ]] || { usage; exit 2; }; output=$2; shift 2 ;;
    --image-version) [[ $# -ge 2 ]] || { usage; exit 2; }; image_version=$2; shift 2 ;;
    --size-mib) [[ $# -ge 2 ]] || { usage; exit 2; }; size_mib=$2; shift 2 ;;
    --profile) [[ $# -ge 2 ]] || { usage; exit 2; }; profile=$2; shift 2 ;;
    --help) usage; exit 0 ;;
    *) usage; exit 2 ;;
  esac
done
[[ -n "$source_root" && -n "$output" && "$image_version" =~ ^[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]] || { usage; exit 2; }
[[ "$size_mib" =~ ^[0-9]+$ && ${#size_mib} -le 5 ]] || { echo 'size must be 64..16384 MiB' >&2; exit 2; }
((10#$size_mib >= 64 && 10#$size_mib <= 16384)) || { echo 'size must be 64..16384 MiB' >&2; exit 2; }
for tool in python3 mkfs.ext4 e2fsck truncate; do command -v "$tool" >/dev/null || { echo "missing prerequisite: $tool" >&2; exit 1; }; done
[[ -d "$source_root" && ! -L "$source_root" ]] || { echo 'source must be a trusted root directory, not a symlink' >&2; exit 1; }
[[ -e "$source_root/sbin/init" || -L "$source_root/sbin/init" ]] || { echo 'trusted rootfs must provide /sbin/init' >&2; exit 1; }
case "$profile" in
  diagnostic)
    [[ -f "$source_root/usr/local/lib/agent-runtime/guest_vsock_echo.py" ]] || {
      echo 'install the diagnostic guest echo in the trusted root directory first' >&2
      exit 1
    }
    ;;
  base|python|node)
    unit="$source_root/etc/systemd/system"
    [[ -x "$source_root/usr/local/bin/guest-agent" && -f "$unit/agent-runtime-guest.service" &&
       -L "$unit/multi-user.target.wants/agent-runtime-guest.service" ]] || {
      echo 'install the guest agent and enable its unit in the trusted root directory first' >&2
      exit 1
    }
    [[ -x "$source_root/usr/sbin/resize2fs" || -x "$source_root/sbin/resize2fs" ]] || {
      echo 'install resize2fs in the trusted root directory first' >&2
      exit 1
    }
    case "$profile" in
      python) [[ -x "$source_root/usr/bin/python3" || -x "$source_root/usr/local/bin/python3" ]] || { echo 'python3 is required for the Python profile' >&2; exit 1; } ;;
      node) [[ -x "$source_root/usr/bin/node" || -x "$source_root/usr/local/bin/node" ]] || { echo 'node is required for the Node.js profile' >&2; exit 1; } ;;
    esac
    ;;
  *) usage; exit 2 ;;
esac

# Atomically reserve a NEW regular file; never truncate an existing path/device.
# Print its stable absolute path for subsequent local operator commands.
output=$(python3 - "$output" "$source_root" <<'PY'
import os,pathlib,stat,sys
p=pathlib.Path(sys.argv[1])
parent=p.parent.resolve(strict=True)
target=parent/p.name
if target.is_relative_to(pathlib.Path(sys.argv[2]).resolve(strict=True)):
    raise SystemExit('output must be outside the trusted input root')
fd=os.open(target,os.O_CREAT|os.O_EXCL|os.O_WRONLY|os.O_NOFOLLOW,0o600)
try:
    if not stat.S_ISREG(os.fstat(fd).st_mode):raise SystemExit('output is not regular')
finally:os.close(fd)
print(target)
PY
)
success=0
cleanup() { if [[ "$success" != 1 ]]; then echo "incomplete new image retained for inspection: $output" >&2; fi; }
trap cleanup EXIT
truncate -s "$((10#$size_mib * 1024 * 1024))" "$output"
# -d populates from a trusted root directory without mounting. Do not use an
# untrusted source tree or an output parent writable by an untrusted process.
mkfs.ext4 -q -F -d "$source_root" "$output"
e2fsck -fn "$output"
python3 - "$output" "$image_version" "$profile" <<'PY'
import datetime,hashlib,json,os,pathlib,sys
p=pathlib.Path(sys.argv[1]);h=hashlib.sha256()
with p.open('rb') as f:
    for chunk in iter(lambda:f.read(1024*1024),b''):h.update(chunk)
manifest = {
    'schema_version': 1, 'image_version': sys.argv[2], 'profile': sys.argv[3],
    'architecture': 'linux/amd64', 'rootfs': {'path': str(p), 'sha256': h.hexdigest(), 'size_bytes': p.stat().st_size},
    'created_at': datetime.datetime.now(datetime.timezone.utc).isoformat(), 'status': 'EXPERIMENTAL',
    'boot_verification': 'BLOCKED_INFRASTRUCTURE', 'reproducible_build': 'NOT_IMPLEMENTED',
    'publisher_authentication': 'UNSIGNED',
}
sidecar=pathlib.Path(str(p)+'.json')
fd=os.open(sidecar,os.O_CREAT|os.O_EXCL|os.O_WRONLY|os.O_NOFOLLOW,0o600)
with os.fdopen(fd,'w') as f:json.dump(manifest,f,indent=2);f.write('\n');f.flush();os.fsync(f.fileno())
print(json.dumps(manifest,indent=2))
PY
success=1
