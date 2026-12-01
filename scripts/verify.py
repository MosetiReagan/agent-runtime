#!/usr/bin/env python3
"""Run verification groups and retain command logs and a structured report."""

import argparse
import datetime
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time


ROOT = Path(__file__).resolve().parents[1]


class Verification:
    def __init__(self, group):
        self.group = group
        self.started = datetime.datetime.now(datetime.timezone.utc).isoformat()
        base = ROOT / ".artifacts" / "verification"
        base.mkdir(parents=True, exist_ok=True)
        self.directory = Path(tempfile.mkdtemp(prefix=f"{group}-", dir=base))
        self.checks = []
        self.require_infra = False

    def record(self, name, status, **details):
        self.checks.append(dict(name=name, status=status, **details))
        print(f"{status:24} {name}", flush=True)

    def run(self, name, args, cwd=ROOT, timeout=300, required=(), env=None):
        missing = [tool for tool in required if not shutil.which(tool)]
        if missing:
            self.record(name, "BLOCKED", reason="Missing " + ", ".join(missing))
            return
        log = self.directory / (name + ".log")
        print(f"Running {name}", flush=True)
        start = time.monotonic()
        with log.open("w", encoding="utf-8") as output:
            try:
                result = subprocess.run(args, cwd=cwd, stdout=output, stderr=subprocess.STDOUT, timeout=timeout, env=env)
                code = result.returncode
            except subprocess.TimeoutExpired:
                code = 124
            except OSError as error:
                print(error, file=output)
                code = 126
        status = {0: "PASSED", 77: "BLOCKED"}.get(code, "FAILED")
        self.record(name, status, argv=[str(arg) for arg in args], exit_code=code, log=log.name,
                    seconds=round(time.monotonic() - start, 2))
        if code != 0:
            print(log.read_text(errors="replace")[-4000:], flush=True)

    def report(self):
        incomplete = [item for item in self.checks if item["status"] in ("BLOCKED_INFRASTRUCTURE", "NOT_RUN")]
        failed = any(item["status"] == "FAILED" for item in self.checks)
        blocked = any(item["status"] == "BLOCKED" for item in self.checks)
        code = 1 if failed else 2 if blocked or ((self.require_infra or self.group == "infrastructure") and incomplete) else 0
        scope = "infrastructure" if self.group == "infrastructure" else "software"
        if self.require_infra:
            scope = "release-qualification"
        status = "FAILED" if code == 1 else "INCOMPLETE" if code else {
            "software": "SOFTWARE_VERIFIED", "infrastructure": "INFRASTRUCTURE_CHECKS_PASSED",
            "release-qualification": "QUALIFIED",
        }[scope]
        report = {"started_at": self.started, "group": self.group, "scope": scope, "status": status,
                  "infrastructure_required": self.require_infra, "infrastructure_incomplete": len(incomplete), "checks": self.checks}
        path = self.directory / "report.json"
        path.write_text(json.dumps(report, indent=2) + "\n")
        print(f"Verification report {path}", flush=True)
        print(f"VERDICT: {status}; scope={scope}; incomplete infrastructure checks={len(incomplete)}", flush=True)
        if scope == "software":
            print("Software verification does not qualify release artifacts or establish KVM isolation.", flush=True)
        return code


def unit(report):
    report.run("format", ["python3", "scripts/verify_source.py", "format"], required=("gofmt", "git"))
    report.run("go-vet", ["go", "vet", "./..."], required=("go",))
    report.run("go-build", ["go", "build", "./..."], required=("go",))
    report.run("go-unit-race", ["go", "test", "-race", "-count=1", "-json", "./..."], required=("go",), timeout=360)
    env = dict(os.environ, PYTHONPATH=str(ROOT / "sdk/python"))
    report.run("python-unit", ["python3", "-m", "unittest", "discover", "-s", "tests", "-v"], env=env)
    report.run("python-wheel", ["python3", "scripts/verify_source.py", "python-sdk"], required=("python3",))
    with tempfile.TemporaryDirectory(prefix="runtime-ts-") as tmp:
        target = Path(tmp) / "sdk"
        shutil.copytree(ROOT / "sdk/typescript", target, ignore=shutil.ignore_patterns("node_modules", "dist"))
        report.run("typescript", ["bash", "-ec", "npm ci --ignore-scripts --no-audit && npm test"],
                   cwd=target, required=("npm",), env=dict(os.environ, RUNSTEAD_CONTRACT_FIXTURES=str(ROOT / "sdk/contracts/behavior.json")))
        report.run("typescript-package", ["python3", str(ROOT / "scripts/verify_typescript_package.py")],
                   cwd=target, required=("npm",))


def integration(report):
    report.run("sdk-cli-workflow", ["go", "test", "-race", "-count=1", "-tags", "integration",
                                   "./tests/integration", "-run", "^TestSimulatedDeveloperWorkflow$", "-v"],
               required=("go", "python3", "node", "npm"))
    report.run("postgres-migrations-hosted", ["python3", "scripts/verify_database.py"], required=("go",), timeout=200)
    report.run("postgres-restore-drill", ["python3", "scripts/verify_database_restore.py", "--output", str(report.directory / "restore-drill.json")],
               required=("go",), timeout=240)
    report.run("control-plane-capacity", ["python3", "scripts/benchmark_control_plane.py", "--output", str(report.directory / "control-plane-capacity.json")],
               required=("go",), timeout=240)
    report.run("guest-image-tooling", ["python3", "-m", "unittest", "discover", "-s", "tests/integration", "-p", "test_guest_image.py", "-v"],
               required=("mkfs.ext4", "e2fsck", "debugfs", "dumpe2fs"))


def security(report):
    for package, target in (("internal/artifacts", "FuzzManifestDecode"), ("internal/relay", "FuzzCapabilityDecode"),
                            ("pkg/protocol", "FuzzBootstrapDecode"), ("pkg/protocol", "FuzzExecutionFrame"), ("internal/execution", "FuzzGuestPath"),
                            ("internal/execution", "FuzzStreamUTF8")):
        report.run("fuzz-" + target, ["go", "test", "./" + package, "-run", "^$", "-fuzz", "^" + target + "$",
                   "-fuzztime", "3s", "-parallel", "2"], required=("go",), timeout=60)

    report.run("go-vulnerabilities", ["govulncheck", "./..."], required=("go", "govulncheck"))
    report.run("npm-audit", ["npm", "audit", "--package-lock-only", "--ignore-scripts", "--json"],
               cwd=ROOT / "sdk/typescript", required=("npm",))


def release(report):
    for name in ("archive", "deb", "rpm"):
        report.run("release-" + name, ["python3", "scripts/verify_release.py", name], required=("go",), timeout=420)


def infrastructure(report, opt_in):
    cases = ("firecracker-jailer-guest", "guest-network-enforcement",
             "cgroup-resource-enforcement", "process-termination-recovery")
    accessible = os.access("/dev/kvm", os.R_OK | os.W_OK)
    if not accessible:
        for name in cases:
            report.record(name, "BLOCKED_INFRASTRUCTURE", reason="The current identity cannot access /dev/kvm.")
        return
    if not opt_in or os.environ.get("RUNTIME_VERIFY_KVM") != "1":
        for name in cases:
            report.record(name, "NOT_RUN", reason="Use the infrastructure target and the qualified-host test plan.")
        return
    report.run("hardware-preflight", ["python3", "scripts/verify_source.py", "hardware"])
    if report.checks[-1]["status"] != "PASSED":
        for name in cases:
            report.record(name, "BLOCKED_INFRASTRUCTURE", reason="Host preflight did not pass.")
        return
    output = report.directory / "qualified-runtime.json"
    socket = os.environ.get("RUNTIME_VERIFY_SOCKET", "/run/agent-runtime/host.sock")
    command = ["python3", "scripts/qualify_runtime.py", "--output", str(output),
               "--socket", socket]
    if os.environ.get("RUNTIME_VERIFY_ARGS"):
        import shlex
        command.extend(shlex.split(os.environ["RUNTIME_VERIFY_ARGS"]))
    report.run("firecracker-jailer-guest", command, timeout=1800)
    if output.exists():
        try:
            evidence = json.loads(output.read_text())
            rows = evidence["measurements"]
            if not isinstance(rows, list) or any(not isinstance(item, dict) or "gate" not in item or "status" not in item for item in rows):
                raise ValueError("malformed measurements")
            network = [item for item in rows if item["gate"] == "network_fixture"]
        except (OSError, ValueError, KeyError, TypeError) as error:
            report.record("guest-network-enforcement", "FAILED", reason="Malformed guest evidence: " + str(error))
            network = None
        if network:
            report.record("guest-network-enforcement", "PASSED" if all(x["status"] == "PASSED" for x in network) else "FAILED")
        elif network is not None:
            report.record("guest-network-enforcement", "NOT_RUN", reason="No approved network fixture was exercised.")
    else:
        report.record("guest-network-enforcement", "NOT_RUN", reason="The guest workload produced no network evidence.")
    jail = os.environ.get("RUNTIME_VERIFY_JAIL_ROOT")
    for name, mode in zip(cases[2:], ("resources", "recovery")):
        if not jail:
            report.record(name, "NOT_RUN", reason="Set RUNTIME_VERIFY_JAIL_ROOT for the dedicated qualification node.")
            continue
        report.run(name, ["python3", "scripts/qualify_host.py", mode, "--jail-root", jail, "--socket", socket,
                          "--template", os.environ.get("RUNTIME_VERIFY_TEMPLATE", "default"),
                          "--disk", os.environ.get("RUNTIME_VERIFY_DISK", "2"), "--output", str(report.directory / (mode + ".json"))], timeout=600)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("group", choices=("all", "unit", "integration", "security", "release", "infrastructure"))
    parser.add_argument("--require-infra", action="store_true", help="require fresh profile evidence bound to release artifact hashes")
    args = parser.parse_args()
    report = Verification(args.group)
    report.require_infra = args.require_infra or os.environ.get("RUNTIME_VERIFY_REQUIRE_INFRA") == "1"
    if args.group == "all":
        for group in (unit, integration, security, release):
            group(report)
        report.run("docs-openapi-syntax", ["python3", "scripts/verify_source.py", "contracts"], required=("git",))
        if not report.require_infra:
            infrastructure(report, False)
    elif args.group == "infrastructure":
        infrastructure(report, True)
    else:
        globals()[args.group](report)
    if report.require_infra:
        evidence = os.environ.get("RUNTIME_VERIFY_EVIDENCE")
        manifest = os.environ.get("RUNTIME_VERIFY_MANIFEST")
        profile = os.environ.get("RUNTIME_VERIFY_PROFILE")
        binary = os.environ.get("RUNTIME_VERIFY_RELEASE_BINARY")
        if not all((evidence, manifest, profile, binary)):
            report.record("release-profile-qualification", "BLOCKED_INFRASTRUCTURE",
                          reason="Set RUNTIME_VERIFY_EVIDENCE, RUNTIME_VERIFY_MANIFEST, RUNTIME_VERIFY_PROFILE and RUNTIME_VERIFY_RELEASE_BINARY.")
        else:
            report.run("release-profile-qualification", ["python3", "scripts/qualification.py", "--evidence", evidence,
                       "--manifest", manifest, "--profile", profile, "--runtime-binary", binary,
                       "--source-commit", subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
                       "--output", str(report.directory / "qualification.json")])
    return report.report()


if __name__ == "__main__":
    raise SystemExit(main())
