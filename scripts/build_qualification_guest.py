#!/usr/bin/env python3
"""Build the pinned amd64 qualification guest without mounting or booting it."""

import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import re
import struct
import subprocess
import tarfile
import tempfile


ROOT = Path(__file__).resolve().parents[1]
PROFILE = ROOT / "images/qualification"
RELEASE_LOCK = ROOT / "configs/firecracker.lock.json"
AMAZON_KEY = "./etc/pki/rpm-gpg/RPM-GPG-KEY-amazon-linux-2023"
# Firecracker describes the x86 MMIO devices in ACPI. The guest mounts devtmpfs
# before systemd reads the bootstrap drive and opens the virtio-vsock listener.
KERNEL_OPTIONS = (
    "ACPI", "BINFMT_ELF", "CGROUPS", "DEVTMPFS", "DEVTMPFS_MOUNT", "EXT4_FS",
    "EXT4_FS_POSIX_ACL", "EXT4_FS_SECURITY", "KVM_GUEST", "SECCOMP", "SERIAL_8250_CONSOLE",
    "VIRTIO_BLK", "VIRTIO_MMIO", "VIRTIO_NET", "VIRTIO_VSOCKETS",
)
SIGNATURE_DOMAIN = b"agent-runtime artifact manifest v1\x00"


def run(*args, **kwargs):
    return subprocess.run(args, check=True, **kwargs)


def capture(*args, **kwargs):
    return run(*args, stdout=subprocess.PIPE, **kwargs).stdout


def sha256(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def verify_digest(path, expected):
    if sha256(path) != expected:
        raise ValueError(f"SHA-256 mismatch for {path.name}")


def fetch(cache, url, expected):
    path = cache / url.rsplit("/", 1)[-1]
    if not path.exists():
        with tempfile.NamedTemporaryFile(dir=cache, prefix=".download-", delete=False) as stream:
            temporary = Path(stream.name)
        try:
            run("curl", "--fail", "--silent", "--show-error", "--location", "--proto", "=https",
                "--proto-redir", "=https", "--retry", "2", "--max-time", "180", "--output", temporary, url)
            verify_digest(temporary, expected)
            temporary.replace(path)
        finally:
            temporary.unlink(missing_ok=True)
    verify_digest(path, expected)
    return path


def write(path, data, mode=0o644):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.unlink(missing_ok=True)
    path.write_bytes(data)
    path.chmod(mode)
    os.chown(path, 0, 0)


def json_file(path, value):
    write(path, (json.dumps(value, indent=2, sort_keys=True) + "\n").encode())


def tar_members(source, destination):
    with tarfile.open(source) as archive:
        for member, target in destination.items():
            entry = archive.getmember(member)
            if not entry.isfile():
                raise ValueError(f"Expected a regular archive member for {member}")
            with archive.extractfile(entry) as stream:
                write(target, stream.read(), 0o755 if entry.mode & 0o111 else 0o644)


def ubuntu_inputs(lock, cache, keyring, work, evidence):
    paths = {name: fetch(cache, f"{lock['url']}/{name}", digest) for name, digest in lock["sha256"].items()}
    key_home = work / "ubuntu-gnupg"
    key_home.mkdir(mode=0o700)
    status = capture("gpgv", "--homedir", key_home, "--keyring", keyring, "--status-fd", "1",
                     paths["SHA256SUMS.gpg"], paths["SHA256SUMS"], text=True)
    valid = [line.split() for line in status.splitlines() if line.startswith("[GNUPG:] VALIDSIG ")]
    if not any(record[2] == lock["signer"] for record in valid):
        raise ValueError("Ubuntu checksum signer does not match the lock")
    signed = {entry[1].lstrip("*"): entry[0] for entry in
              (line.split(maxsplit=1) for line in paths["SHA256SUMS"].read_text().splitlines())}
    for name in (lock["rootfs"], lock["package_list"]):
        if signed.get(name) != lock["sha256"][name]:
            raise ValueError(f"Ubuntu signed manifest does not cover {name}")
    for name in ("SHA256SUMS", "SHA256SUMS.gpg", lock["package_list"]):
        write(evidence / "ubuntu" / name, paths[name].read_bytes())
    return paths[lock["rootfs"]], paths[lock["package_list"]]


def rpm_member(package, member):
    with subprocess.Popen(("rpm2cpio", package), stdout=subprocess.PIPE) as extractor:
        data = capture("cpio", "-i", "--quiet", "--to-stdout", member, stdin=extractor.stdout)
        extractor.stdout.close()
        if extractor.wait() or not data:
            raise ValueError(f"Missing RPM member {member}")
    return data


def kernel_inputs(lock, cache, work, bundle):
    evidence = bundle / "provenance/amazon"
    release = fetch(cache, lock["system_release_url"], lock["system_release_sha256"])
    kernel = fetch(cache, lock["url"], lock["sha256"])
    source = fetch(cache, lock["source_url"], lock["source_sha256"])
    key = evidence / "RPM-GPG-KEY-amazon-linux-2023"
    write(key, rpm_member(release, AMAZON_KEY))
    home = work / "amazon-gnupg"
    home.mkdir(mode=0o700)
    records = capture("gpg", "--homedir", home, "--batch", "--with-colons", "--show-keys", key, text=True)
    fingerprints = [line.split(":")[9] for line in records.splitlines() if line.startswith("fpr:")]
    if fingerprints != [lock["signer"]]:
        raise ValueError("Amazon Linux signing key does not match the lock")
    database = work / "rpmdb"
    run("rpmkeys", "--dbpath", database, "--import", key)
    for package in (release, kernel, source):
        log = capture("rpmkeys", "--dbpath", database, "--checksig", "--verbose", package, text=True)
        # This isolated RPM database contains only the key whose full
        # fingerprint was verified above; short IDs are not a trust selector.
        if not re.search(r"signature.*: OK", log, re.IGNORECASE) or re.search(r"NOKEY|NOT OK|BAD", log):
            raise ValueError(f"Expected Amazon Linux signature on {package.name}")
    declaration = capture("rpm", "--dbpath", database, "-qp", "--qf", "%{LICENSE}\n%{SOURCERPM}\n",
                          kernel, text=True).splitlines()
    if declaration != [lock["license"], lock["source_rpm"]]:
        raise ValueError("Kernel license or source RPM differs from the lock")
    modules = "./lib/modules/" + lock["module_dir"]
    image = bundle / "kernel"
    config = evidence / "kernel.config"
    write(image, rpm_member(kernel, modules + "/vmlinux"))
    write(config, rpm_member(kernel, modules + "/config"))
    verify_digest(image, lock["vmlinux_sha256"])
    verify_digest(config, lock["config_sha256"])
    with image.open("rb") as stream:
        header = stream.read(20)
    if header[:6] != b"\x7fELF\x02\x01" or struct.unpack_from("<H", header, 18)[0] != 62:
        raise ValueError("Kernel must be an uncompressed x86-64 ELF image")
    flags = set(config.read_text().splitlines())
    for name in KERNEL_OPTIONS:
        if f"CONFIG_{name}=y" not in flags:
            raise ValueError(f"Kernel is missing built-in CONFIG_{name}")
    linux = "linux-" + lock["version"].split("-")[0]
    with tarfile.open(fileobj=io.BytesIO(rpm_member(source, linux + ".tar.xz")), mode="r:xz") as sources:
        for member, name in (("COPYING", "linux-COPYING"), ("LICENSES/preferred/GPL-2.0", "linux-GPL-2.0")):
            with sources.extractfile(linux + "/" + member) as stream:
                write(bundle / "licenses" / name, stream.read())
    return declaration


def inventory(tree, published, output):
    rows = capture("dpkg-query", "--admindir=" + str(tree / "var/lib/dpkg"), "-W", "-f",
                   "${db:Status-Abbrev}\t${binary:Package}\t${Version}\t${source:Package}\t${source:Version}\n",
                   text=True)
    packages = {}
    for line in rows.splitlines():
        status, name, version, source, source_version = line.split("\t")
        if status != "ii ":
            continue
        declared = f"/usr/share/doc/{name.split(':')[0]}/copyright"
        license_path = (tree / declared.lstrip("/")).resolve(strict=True)
        if not license_path.is_relative_to(tree) or not license_path.is_file() or not license_path.stat().st_size:
            raise ValueError(f"Missing vendor copyright for {name}")
        packages[name] = {"version": version, "source": source, "source_version": source_version,
                          "copyright": declared, "copyright_sha256": sha256(license_path)}
    expected = dict(line.split() for line in published.read_text().splitlines())
    if not expected or expected != {name: value["version"] for name, value in packages.items()}:
        raise ValueError("Extracted package versions do not match Canonical's signed package list")
    json_file(output, packages)
    return len(packages)


def prepare_tree(tree, runtime, bundle):
    root_license = tree / "usr/share/doc/agent-runtime-guest"
    dest = {"bin/guest-agent": tree / "usr/local/bin/guest-agent",
            "bin/agent-runtime": bundle.parent / "agent-runtime",
            "bin/GO-NOTICES": root_license / "GO-NOTICES",
            "LICENSE": root_license / "LICENSE"}
    tar_members(runtime, dest)
    for name in ("LICENSE", "GO-NOTICES"):
        write(bundle / "licenses" / f"agent-runtime-{name}", (root_license / name).read_bytes())
    units = tree / "etc/systemd/system"
    guest = "agent-runtime-guest.service"
    write(units / guest, (ROOT / "deployments/systemd" / guest).read_bytes())
    (units / "multi-user.target.wants" / guest).symlink_to("../" + guest)
    for unit in ("ssh.service", "ssh.socket", "systemd-networkd.service", "systemd-networkd.socket",
                 "systemd-networkd-wait-online.service", "systemd-resolved.service", "systemd-timesyncd.service",
                 "apt-daily.timer", "apt-daily-upgrade.timer"):
        path = units / unit
        path.unlink(missing_ok=True)
        path.symlink_to("/dev/null")
    write(tree / "etc/cloud/cloud-init.disabled", b"")
    write(tree / "etc/machine-id", b"")
    write(tree / "etc/hostname", b"agent-runtime-test\n")
    write(tree / "etc/fstab", b"/dev/vda / ext4 defaults 0 1\n")
    write(tree / "etc/resolv.conf", b"# Set by the guest agent when DNS is configured.\n")
    (tree / "var/lib/systemd/random-seed").unlink(missing_ok=True)
    for key in (tree / "etc/ssh").glob("ssh_host_*"):
        key.unlink()


def archive_attributes(archive):
    attributes = []
    with tarfile.open(archive, "r|xz") as files:
        for member in files:
            for field, value in member.pax_headers.items():
                if not field.startswith("SCHILY.xattr."):
                    continue
                name = field.removeprefix("SCHILY.xattr.")
                path = "/" + member.name.removeprefix("./")
                if (".." in Path(path).parts or not re.fullmatch(r"/[A-Za-z0-9_./+-]+", path)
                        or not re.fullmatch(r"[A-Za-z0-9_.-]+", name)):
                    raise ValueError(f"Unsupported archive attribute on {member.name}")
                attributes.append((path, name, value.encode("utf-8", "surrogateescape")))
    return attributes


def debugfs_batch(image, filename, work, env, modify=False):
    args = ["-w"] if modify else []
    result = run("debugfs", *args, "-f", filename, image, stdout=subprocess.DEVNULL,
                 stderr=subprocess.PIPE, cwd=work, env=env, text=True)
    if any(not line.startswith("debugfs ") for line in result.stderr.splitlines()):
        raise ValueError(result.stderr.strip())


def posix_acl_entries(value):
    if value[:4] != struct.pack("<I", 2) or (len(value) - 4) % 8:
        raise ValueError("Invalid Linux POSIX ACL format")
    entries = []
    for tag, permissions, identity in struct.iter_unpack("<HHI", value[4:]):
        if tag not in (0x01, 0x02, 0x04, 0x08, 0x10, 0x20) or permissions > 7:
            raise ValueError("Invalid Linux POSIX ACL entry")
        # ext4 stores an ID only for named user and group entries.
        entries.append((tag, permissions, identity if tag in (0x02, 0x08) else None))
    return entries


def restore_attributes(image, work, env, attributes):
    with (work / "attribute-set").open("w") as setter, (work / "attribute-get").open("w") as getter:
        for index, (path, name, value) in enumerate(attributes):
            filename = f"attribute-{index}"
            (work / filename).write_bytes(value)
            setter.write(f"ea_set -f {filename} {path} {name}\n")
            getter.write(f"ea_get -f {filename}.verify {path} {name}\n")
    debugfs_batch(image, "attribute-set", work, env, modify=True)
    debugfs_batch(image, "attribute-get", work, env)
    for index, (path, name, value) in enumerate(attributes):
        actual = (work / f"attribute-{index}.verify").read_bytes()
        if name in ("system.posix_acl_access", "system.posix_acl_default"):
            matches = posix_acl_entries(actual) == posix_acl_entries(value)
        else:
            matches = actual == value
        if not matches:
            raise ValueError(f"Extended attribute {name} changed on {path}")


def normalize_inode_times(image, epoch, work, env):
    groups = capture("dumpe2fs", "-g", image, stderr=subprocess.DEVNULL, env=env, text=True)
    with image.open("rb") as disk, (work / "inode-times").open("w") as commands:
        # ext4 superblock fields give the bitmap dimensions. dumpe2fs supplies
        # the bitmap location for each group, including flex_bg layouts.
        disk.seek(1024)
        superblock = disk.read(1024)
        total = struct.unpack_from("<I", superblock)[0]
        block = 1024 << struct.unpack_from("<I", superblock, 24)[0]
        per_group = struct.unpack_from("<I", superblock, 40)[0]
        first = struct.unpack_from("<I", superblock, 84)[0]
        inodes = [2]
        for line in groups.splitlines():
            fields = line.split(":")
            if not fields[0].isdigit():
                continue
            group, bitmap = int(fields[0]), int(fields[5])
            disk.seek(bitmap * block)
            bits = disk.read((per_group + 7) // 8)
            for index in range(min(per_group, total - group * per_group)):
                inode = group * per_group + index + 1
                if inode >= first and bits[index // 8] & (1 << (index % 8)):
                    inodes.append(inode)
        for inode in inodes:
            for field in ("atime", "mtime", "ctime", "crtime"):
                commands.write(f"set_inode_field <{inode}> {field} @{epoch}\n")
    debugfs_batch(image, "inode-times", work, env, modify=True)


def build_ext4(tree, image, settings, epoch, work, attributes=()):
    env = dict(os.environ, LC_ALL="C", TZ="UTC", E2FSPROGS_FAKE_TIME=str(epoch), MKE2FS_CONFIG=str(PROFILE / "mke2fs.conf"))
    with image.open("xb") as stream:
        stream.truncate(settings["size_mib"] << 20)
    options = "root_owner=0:0,lazy_itable_init=0,lazy_journal_init=0,hash_seed=" + settings["hash_seed"]
    run("mke2fs", "-q", "-F", "-t", "ext4", "-b", "4096", "-m", "0", "-U", settings["uuid"],
        "-L", "agent-runtime", "-E", options, "-d", tree, image, env=env)
    if attributes:
        restore_attributes(image, work, env, attributes)
    normalize_inode_times(image, epoch, work, env)
    run("e2fsck", "-f", "-n", image, env=env)
    image.chmod(0o644)


def manifests(bundle, work, lock, fc_version, key):
    local_dir = bundle.resolve()
    install_dir = Path(lock["install_dir"])
    ubuntu, kernel = lock["ubuntu"], lock["kernel"]
    artifact_info = {
        "firecracker": ("firecracker", fc_version, lock["firecracker_url"]),
        "jailer": ("jailer", fc_version, lock["firecracker_url"]),
        "kernel": ("kernel", kernel["version"], kernel["url"]),
        "rootfs": ("rootfs.ext4", lock["image_version"], ubuntu["url"] + "/" + ubuntu["rootfs"]),
    }
    manifest = {"schema_version": 1, "architecture": "linux/amd64",
                "operator_trust_acknowledged": True, "provenance_reference": ubuntu["url"], "artifacts": {}}
    for name, (file, version, source) in artifact_info.items():
        manifest["artifacts"][name] = {"path": str(install_dir / file), "version": version,
                                       "source": source, "sha256": sha256(bundle / file)}
    cli = work / "agent-runtime"
    public = bundle / "publisher.pem"
    run("openssl", "pkey", "-in", key, "-pubout", "-out", public)
    installed = bundle / "artifacts.json"
    signature = bundle / "artifacts.sig"
    json_file(installed, manifest)
    for item in manifest["artifacts"].values():
        item["path"] = str(local_dir / Path(item["path"]).name)
    staged = work / "local-artifacts.json"
    local_sig = work / "local-artifacts.sig"
    json_file(staged, manifest)
    run(cli, "artifacts", "sign", "--manifest", staged, "--private-key", key, "--output", local_sig)
    verify = (cli, "artifacts", "verify", "--public-key", public, "--release-lock", RELEASE_LOCK, "--json")
    staged_result = json.loads(capture(*verify, "--manifest", staged, "--signature", local_sig))

    # The CLI signs only after hashing files at the manifest paths. Verify the
    # staged bytes above, then sign the same digests for the dedicated host's
    # installation paths using the format in internal/artifacts/signature.go.
    payload = work / "installed-manifest-payload"
    payload.write_bytes(SIGNATURE_DOMAIN + installed.read_bytes())
    run("openssl", "pkeyutl", "-sign", "-rawin", "-inkey", key, "-in", payload, "-out", signature)
    result = subprocess.run((*verify, "--manifest", installed, "--signature", signature), capture_output=True, text=True)
    # The CLI emits its authenticated result even if the installation paths
    # are absent on this build host.
    if (result.returncode not in (0, 1) or not result.stdout
            or json.loads(result.stdout)["publisher_authentication"] != "VERIFIED"):
        raise ValueError(f"Installed manifest signature failed verification: {result.stderr.strip()}")
    return staged_result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--runtime-archive", type=Path, required=True)
    parser.add_argument("--cache", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--ubuntu-keyring", type=Path, default=Path("/usr/share/keyrings/ubuntu-cloudimage-keyring.gpg"))
    parser.add_argument("--signing-key", type=Path)
    parser.add_argument("--acknowledge-provenance", action="store_true")
    args = parser.parse_args()
    if not os.environ.get("FAKEROOTKEY"):
        parser.error("run under fakeroot to preserve guest ownership")
    if not args.acknowledge_provenance:
        parser.error("review the pinned provenance and pass --acknowledge-provenance; a generated key is not publisher trust")
    key = Path(os.path.abspath(args.signing_key)) if args.signing_key is not None else None
    if key is not None and not key.is_file():
        parser.error("signing key must be an existing file")
    os.umask(0o077)
    os.environ.update(LC_ALL="C", TZ="UTC")
    lock = json.loads((PROFILE / "inputs.lock.json").read_text())
    version = capture("mke2fs", "-V", stderr=subprocess.STDOUT, text=True)
    if f"mke2fs {lock['filesystem']['e2fsprogs']} " not in version:
        raise ValueError("mke2fs version differs from the lock")
    fc = json.loads(RELEASE_LOCK.read_text())
    verify_digest(args.runtime_archive, lock["runtime"]["sha256"])
    args.cache.mkdir(parents=True, exist_ok=True)
    output = args.output.absolute()
    if output.exists() or output.is_symlink():
        parser.error("output directory must be new")
    output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".qualification-", dir=output.parent) as directory:
        work = Path(directory)
        bundle, tree = work / "bundle", work / "tree"
        bundle.mkdir()
        tree.mkdir()
        evidence = bundle / "provenance"
        linux_root, packages = ubuntu_inputs(lock["ubuntu"], args.cache, args.ubuntu_keyring.resolve(strict=True), work, evidence)
        run("tar", "--extract", "--xz", "--file", linux_root, "--directory", tree,
            "--numeric-owner", "--same-owner", "--same-permissions", "--no-xattrs", "--no-acls")
        attributes = archive_attributes(linux_root)
        count = inventory(tree, packages, evidence / "ubuntu-packages.json")
        prepare_tree(tree, args.runtime_archive, bundle)
        print(f"Verified {count} Ubuntu package versions and copyright files.", flush=True)
        kernel_license = kernel_inputs(lock["kernel"], args.cache, work, bundle)
        fc_archive = fetch(args.cache, lock["firecracker_url"], fc["archive_sha256"])
        version = fc["version"]
        prefix = f"release-{version}-x86_64"
        members = {f"{prefix}/{name}-{version}-x86_64": bundle / name for name in ("firecracker", "jailer")}
        members.update({f"{prefix}/{name}": bundle / "licenses" / f"firecracker-{name}"
                        for name in ("LICENSE", "NOTICE", "THIRD-PARTY")})
        tar_members(fc_archive, members)
        build_ext4(tree, bundle / "rootfs.ext4", lock["filesystem"], lock["source_date_epoch"], work, attributes)
        if key is None:
            key = work / "local-test-key.pem"
            run("openssl", "genpkey", "-algorithm", "ED25519", "-out", key)
        verification = manifests(bundle, work, lock, version, key)
        json_file(evidence / "verification.json", {
            "status": verification["status"], "publisher_authentication": verification["publisher_authentication"],
            "installed_manifest_signature": "VERIFIED",
            "ubuntu_package_count": count, "ubuntu_signer": lock["ubuntu"]["signer"],
            "amazon_signer": lock["kernel"]["signer"], "kernel_license": kernel_license[0],
            "kernel_source_rpm": kernel_license[1], "ubuntu_extended_attributes": len(attributes),
            "boot_verification": "BLOCKED_INFRASTRUCTURE",
            "publisher_key_scope": "operator-supplied" if args.signing_key else "throwaway-test-only",
            "guest_execution_profile": "privileged",
        })
        write(bundle / "inputs.lock.json", (PROFILE / "inputs.lock.json").read_bytes())
        write(bundle / "firecracker.lock.json", RELEASE_LOCK.read_bytes())
        host = json.loads((ROOT / "configs/host.example.json").read_text())
        install = Path(lock["install_dir"])
        for field, filename in (("manifest", "artifacts.json"), ("artifact_publisher", "publisher.pem"),
                                ("manifest_signature", "artifacts.sig"), ("release_lock", "firecracker.lock.json")):
            host["backend"][field] = str(install / filename)
        json_file(bundle / "host.qualification.example.json", host)
        hashes = [f"{sha256(path)}  {path.relative_to(bundle)}\n"
                  for path in sorted(bundle.rglob("*")) if path.is_file()]
        write(bundle / "SHA256SUMS", "".join(hashes).encode())
        run("mv", "-T", "--no-clobber", bundle, output)
        if bundle.exists():
            raise ValueError(f"Could not publish to {output}")
        print(f"{sha256(output / 'rootfs.ext4')}  {output / 'rootfs.ext4'}")


if __name__ == "__main__":
    main()
