#!/usr/bin/env python3
"""Verify packaging from a committed checkout with a temporary signing key."""

import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile


ROOT = Path(__file__).resolve().parents[1]
VERSION = "0.1.0-dev.verify"
BUNDLE = f"runstead-{VERSION}-linux-amd64"
BINARIES = {"runstead", "agent-runtime", "host-agent", "guest-agent", "runtime", "control-plane"}


def run(*args, **options):
    print("+", *args, flush=True)
    return subprocess.run(args, check=True, text=True, timeout=options.pop("timeout", 420), **options)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def main():
    mode = sys.argv[1]
    tools = {
        "archive": ("git", "gpg", "gpgv", "tar", "gzip", "sha256sum"),
        "deb": ("git", "dpkg-deb"),
        "rpm": ("git", "rpmbuild", "rpm"),
    }[mode]
    missing = [tool for tool in tools if not shutil.which(tool)]
    if missing:
        print("BLOCKED. Missing " + ", ".join(missing))
        return 77
    dirty = run("git", "status", "--porcelain", cwd=ROOT, capture_output=True)
    if dirty.stdout.strip():
        print("Commit the source being verified so release packaging uses an exact revision.")
        return 1
    env = os.environ.copy()
    env.pop("RUNSTEAD_SIGNING_KEY", None)
    env.pop("AGENT_RUNTIME_SIGNING_KEY", None)
    env.pop("SOURCE_DATE_EPOCH", None)
    with tempfile.TemporaryDirectory(prefix="runtime-release-check-") as tmp:
        work = Path(tmp)
        checkout = work / "checkout"
        run("git", "clone", "--quiet", "--shared", ROOT, checkout)
        revision = run("git", "rev-parse", "HEAD", cwd=checkout, capture_output=True).stdout.strip()
        print(f"Verifying release inputs from {revision}", flush=True)
        if mode in ("deb", "rpm"):
            package = work / "packages"
            run("bash", "scripts/package.sh", mode, VERSION, package, cwd=checkout, env=env)
            artifact, = package.glob(f"*.{mode}")
            info = ("dpkg-deb", "--info") if mode == "deb" else ("rpm", "-qpi")
            contents = ("dpkg-deb", "--contents") if mode == "deb" else ("rpm", "-qpl")
            run(*info, artifact)
            files = run(*contents, artifact, capture_output=True).stdout
            required = [f"/usr/lib/agent-runtime/{name}" for name in BINARIES - {"runstead", "agent-runtime"}]
            required += ["/usr/bin/runstead", "/usr/bin/agent-runtime", "agent-runtime-host.service", "agent-runtime-api.service",
                         "agent-runtime-control-plane.service", "009_machine_inventory.sql", "GO-NOTICES"]
            for member in required:
                if member not in files:
                    raise RuntimeError(f"{mode} package is missing {member}")
            if mode == "deb":
                control = work / "control"
                run("dpkg-deb", "--control", artifact, control)
                for name in ("postinst", "prerm", "postrm"):
                    script = control / name
                    if not script.is_file() or not os.access(script, os.X_OK):
                        raise RuntimeError("package service hook missing: " + name)
                    run("sh", "-n", script)
            else:
                hooks = run("rpm", "-qp", "--scripts", artifact, capture_output=True).stdout
                if "systemd-sysusers" not in hooks or "daemon-reload" not in hooks:
                    raise RuntimeError("RPM service-account/systemd hooks are missing")
            print(f"{digest(artifact)}  {artifact.name}")
            return 0

        local_keyring = work / "gnupg"
        local_keyring.mkdir(mode=0o700)
        env["GNUPGHOME"] = str(local_keyring)
        run("gpg", "--batch", "--pinentry-mode", "loopback", "--passphrase", "",
            "--quick-generate-key", "Runtime Verification <fixture@example.invalid>", "ed25519", "sign", "1d", env=env)
        keys = run("gpg", "--batch", "--with-colons", "--list-secret-keys", env=env, capture_output=True)
        fingerprint = next(line.split(":")[9] for line in keys.stdout.splitlines() if line.startswith("fpr:"))
        keyring = work / "trusted.gpg"
        run("gpg", "--batch", "--output", keyring, "--export", fingerprint, env=env)
        try:
            run("bash", "scripts/release.sh", VERSION, cwd=checkout, env=dict(env, RUNSTEAD_SIGNING_KEY=fingerprint))
            bundle = checkout / ".artifacts" / BUNDLE
            run("gpgv", "--keyring", keyring, "SHA256SUMS.asc", "SHA256SUMS", cwd=bundle, env=env)
            run("sha256sum", "--check", "--strict", "SHA256SUMS", cwd=bundle)
            sbom = json.loads((bundle / f"{BUNDLE}.spdx.json").read_text())
            components = {item["name"]: item for item in sbom["packages"]}
            if any(item["licenseDeclared"] == "NOASSERTION" for item in components.values()):
                raise RuntimeError("current distributed component has an unreviewed declared license")
            with tarfile.open(bundle / f"{BUNDLE}.tar.gz", "r:gz") as archive:
                if archive.pax_headers.get("comment") != revision:
                    raise RuntimeError("archive provenance does not match the source")
                for member in ("scripts/build_qualification_guest.py", "images/qualification/inputs.lock.json",
                               "images/qualification/mke2fs.conf", "docs/deployment/QUALIFICATION_GUEST.md",
                               "sdk/python/runstead/__init__.py", "sdk/python/agent_runtime/__init__.py",
                               "sdk/python/LICENSE", "sdk/python/NOTICE",
                               "sdk/typescript/src/index.ts", "sdk/typescript/package-lock.json", "sdk/typescript/LICENSE", "sdk/typescript/NOTICE"):
                    if not archive.getmember(member).isfile():
                        raise RuntimeError(f"archive qualification input is not a file: {member}")
                go_root = Path(run("go", "env", "GOROOT", capture_output=True).stdout.strip())
                with archive.extractfile("bin/GO-NOTICES") as notices:
                    text = notices.read()
                    if any((go_root / name).read_bytes() not in text for name in ("LICENSE", "PATENTS")):
                        raise RuntimeError("Go redistribution notices are missing")
                for name in BINARIES:
                    with archive.extractfile("bin/" + name) as member:
                        if hashlib.file_digest(member, "sha256").hexdigest() != components[name]["checksums"][0]["checksumValue"]:
                            raise RuntimeError(f"SBOM digest mismatch for {name}")
            prefix = work / "prefix"
            run("bash", "scripts/install.sh", "--prefix", prefix, cwd=checkout, env=env)
            for name in BINARIES:
                installed = prefix / ("bin" if name in ("runstead", "agent-runtime") else "lib/agent-runtime") / name
                if digest(installed) != digest(checkout / "bin" / name):
                    raise RuntimeError("prefix installation changed binary: " + name)
            reproduced = run("bash", "scripts/reproduce.sh", VERSION, cwd=checkout, env=env, capture_output=True)
            print(reproduced.stdout, end="")
            if (bundle / "SHA256SUMS").read_text().splitlines() != reproduced.stdout.splitlines()[-3:]:
                raise RuntimeError("signed bundle payload differs from the independently reproduced bundle")
        finally:
            subprocess.run(["gpgconf", "--kill", "gpg-agent"], env=env, check=False, timeout=10)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
