#!/usr/bin/env python3
"""Measure cgroups or recover after stopping a VMM created by this check."""

import argparse
import hashlib
import json
import os
import platform
from pathlib import Path
import re
import signal
import stat
import sys
import time
import uuid

ROOT = Path(__file__).resolve().parents[1]
sys.path[:0] = [str(ROOT / "sdk/python"), str(ROOT)]
from runstead import Client, RuntimeErrorResponse
from scripts.qualify_runtime import cleanup_failed_create


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def process_start(proc_stat):
    closing = proc_stat.rfind(") ")
    if closing < 0:
        raise ValueError("invalid proc stat record")
    fields = proc_stat[closing + 2:].split()
    if len(fields) <= 19 or fields[0] in ("Z", "X"):
        raise ValueError("process is unavailable")
    return int(fields[19])


def configured_receipt(root, identifier):
    require(re.fullmatch(r"[a-f0-9]{32}", identifier), "unexpected local machine identifier")
    directory = root / ".host-state"
    info = directory.lstat()
    require(stat.S_ISDIR(info.st_mode) and info.st_uid == 0 and not info.st_mode & 0o077,
            "supervisor receipt directory must be private and root-owned")
    fd = os.open(directory / f"{identifier}.json", os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, "rb") as stream:
        info = os.fstat(stream.fileno())
        require(stat.S_ISREG(info.st_mode) and info.st_uid == 0 and not info.st_mode & 0o077 and info.st_size <= 8192,
                "unexpected supervisor receipt file")
        return json.load(stream)


def verify_process(receipt, identifier, resources, proc):
    require(receipt.get("ready") and receipt["boot"] == Path("/proc/sys/kernel/random/boot_id").read_text().strip(),
            "receipt does not identify a ready guest in this boot")
    require(process_start((proc / "stat").read_text()) == receipt["start"], "recorded process start time differs")
    status = dict(line.split(":", 1) for line in (proc / "status").read_text().splitlines() if ":" in line)
    require(int(status["Uid"].split()[0]) == receipt["uid"] > 0 and int(status["Gid"].split()[0]) == receipt["gid"] > 0,
            "Jailer UID/GID differs from the assigned identity")
    require(status.get("Seccomp", "").strip() == "2", "VMM seccomp filters are not active")
    group = "/" + receipt["cgroup_parent"] + "/" + identifier
    require("0::" + group in (proc / "cgroup").read_text().splitlines(), "VMM is outside its assigned cgroup")
    root = Path("/sys/fs/cgroup")
    path = (root / group.lstrip("/")).resolve(strict=True)
    require(path.is_relative_to(root) and path.name == identifier, "invalid delegated cgroup")
    expected = {"cpu.max": f"{resources['cpu'] * 100000} 100000",
                "memory.max": str((resources["memory_mb"] + 128) << 20), "pids.max": "128"}
    checked = {field: (path / field).read_text().strip() for field in expected}
    require(checked == expected, "kernel cgroup limits differ from the allocation")
    return checked


def verify_chroot(proc_root, expected_root):
    # /proc/PID/root is a kernel magic link. After pivot_root, readlink may be
    # "/" in that process's mount namespace. Compare the actual directory object
    # reached through the link, not its namespace-relative textual spelling.
    actual = proc_root.stat()
    expected = expected_root.stat()
    require(stat.S_ISDIR(actual.st_mode) and os.path.samestat(actual, expected),
            "VMM root is not the assigned jail directory")
    return {"device": actual.st_dev, "inode": actual.st_ino}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("resources", "recovery"))
    parser.add_argument("--jail-root", type=Path, required=True)
    parser.add_argument("--socket", required=True)
    parser.add_argument("--template", default="default")
    parser.add_argument("--disk", type=int, default=2)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    if os.environ.get("RUNTIME_VERIFY_KVM") != "1" or not args.jail_root.is_absolute() or not Path(args.socket).is_absolute():
        parser.error("explicit KVM qualification and absolute jail and socket paths are required")
    key = os.environ.get("RUNSTEAD_API_KEY") or os.environ.get("AGENT_RUNTIME_API_KEY")
    if not key:
        parser.error("set the qualification tenant's API key")
    client = Client(key, "unix://" + args.socket, read_retries=0)
    runtime_identity = client.request("GET", "/version")
    resources = {"cpu": 1, "memory_mb": 256, "disk_gb": args.disk}
    try:
        machine = client.machines.create(args.template, resources, idempotency_key=str(uuid.uuid4()))
    except RuntimeErrorResponse as error:
        cleanup_failed_create(client, error)
        raise
    try:
        machine.wait_for_state("RUNNING")
        receipt = configured_receipt(args.jail_root, machine.id)
        pid = receipt["pid"]
        require(isinstance(pid, int) and pid > 1, "invalid receipt PID")
        fd = os.pidfd_open(pid)
        try:
            checked = verify_process(receipt, machine.id, resources, Path(f"/proc/{pid}"))
            base = receipt.get("jail_base", "")
            require(base and Path(base).name == base and base not in (".", ".."), "invalid recorded jail base")
            expected_root = (args.jail_root / base / machine.id / "root").resolve(strict=True)
            chroot_identity = verify_chroot(Path(f"/proc/{pid}/root"), expected_root)
            with open(f"/proc/{pid}/exe", "rb") as executable:
                vmm_sha256 = hashlib.file_digest(executable, "sha256").hexdigest()
            if args.mode == "recovery":
                marker = uuid.uuid4().hex.encode()
                machine.upload("qualification-recovery-marker", marker)
                signal.pidfd_send_signal(fd, signal.SIGTERM)
                machine.wait_for_state("FAILED", timeout=90)
                machine.start()
                machine.wait_for_state("RUNNING", timeout=150)
                require(machine.download("qualification-recovery-marker") == marker, "recovered disk differs")
        finally:
            os.close(fd)
    finally:
        machine.destroy()
        machine.wait_for_state("DESTROYED", timeout=120)
    require(not expected_root.parent.exists(), "owned jail directory remained after destroy")
    require(not (args.jail_root / ".host-state" / (machine.id + ".json")).exists(), "owned supervisor receipt remained after destroy")
    require(not (Path("/sys/fs/cgroup") / receipt["cgroup_parent"] / machine.id).exists(), "owned cgroup remained after destroy")
    require(client.request("GET", "/version") == runtime_identity, "runtime changed during the host check")
    result = {"status": "PASSED", "machine_id": machine.id, "check": args.mode, "cgroups": checked,
              "seccomp": "filter", "chroot": str(expected_root), "firecracker_sha256": vmm_sha256,
              "chroot_identity": chroot_identity, "harness_sha256": hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
              "runtime_identity": runtime_identity, "host": {"kernel": platform.release(), "architecture": platform.machine()},
              "cleanup": "destroyed", "observed_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())}
    if args.output:
        with args.output.open("x") as output:
            json.dump(result, output, indent=2)
            output.write("\n")
    print(json.dumps(result))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
