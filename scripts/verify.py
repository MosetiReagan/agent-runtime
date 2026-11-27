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
        report = {"started_at": self.started, "group": self.group, "checks": self.checks}
        path = self.directory / "report.json"
        path.write_text(json.dumps(report, indent=2) + "\n")
        print(f"Verification report {path}", flush=True)
        if any(item["status"] == "FAILED" for item in self.checks):
            return 1
        if any(item["status"] == "BLOCKED" for item in self.checks):
            return 2
        if self.group == "infrastructure" and any(item["status"] in ("BLOCKED_INFRASTRUCTURE", "NOT_RUN") for item in self.checks):
            return 2
        return 0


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
        report.run("typescript", ["bash", "-ec", "npm ci --ignore-scripts --no-audit && npm run build"],
                   cwd=target, required=("npm",))


def integration(report):
    report.run("sdk-cli-workflow", ["go", "test", "-race", "-count=1", "-tags", "integration",
                                   "./tests/integration", "-run", "^TestSimulatedDeveloperWorkflow$", "-v"],
               required=("go", "python3"))
    report.run("postgres-migrations-hosted", ["python3", "scripts/verify_database.py"], required=("go",), timeout=200)
    report.run("guest-image-tooling", ["python3", "-m", "unittest", "discover", "-s", "tests/integration", "-p", "test_guest_image.py", "-v"],
               required=("mkfs.ext4", "e2fsck", "debugfs", "dumpe2fs"))


def security(report):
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
        evidence = json.loads(output.read_text())
        network = [item for item in evidence["measurements"] if item["gate"] == "network_fixture"]
        if network:
            report.record("guest-network-enforcement", "PASSED" if all(x["status"] == "PASSED" for x in network) else "FAILED")
        else:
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
                          "--disk", os.environ.get("RUNTIME_VERIFY_DISK", "2")], timeout=600)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("group", choices=("all", "unit", "integration", "security", "release", "infrastructure"))
    args = parser.parse_args()
    report = Verification(args.group)
    if args.group == "all":
        for group in (unit, integration, security, release):
            group(report)
        report.run("docs-openapi-syntax", ["python3", "scripts/verify_source.py", "contracts"], required=("git",))
        infrastructure(report, False)
    elif args.group == "infrastructure":
        infrastructure(report, True)
    else:
        globals()[args.group](report)
    return report.report()


if __name__ == "__main__":
    raise SystemExit(main())
