#!/usr/bin/env python3
"""Measure lifecycle and recovery gates on a dedicated, qualified KVM host."""

import argparse
import concurrent.futures
import json
import os
from pathlib import Path
import platform
import re
import shlex
import statistics
import sys
import threading
import time
import uuid
from urllib.parse import urlsplit

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "sdk" / "python"))
from runstead import Client, RuntimeErrorResponse


class Evidence:
    def __init__(self):
        self._lock = threading.Lock()
        self.rows = []
        self.failures = []

    def measure(self, gate, fn):
        mark = time.perf_counter_ns()
        try:
            value = fn()
        except Exception as error:
            self.record(gate, mark, "FAILED", type(error).__name__)
            raise
        self.record(gate, mark, "PASSED")
        return value

    def record(self, gate, began, status, detail=""):
        elapsed = (time.perf_counter_ns() - began) / 1_000_000
        with self._lock:
            self.rows.append({"gate": gate, "status": status, "elapsed_ms": round(elapsed, 3), "detail": detail})
            if status != "PASSED":
                self.failures.append(gate)

    def summary(self):
        groups = {}
        for row in self.rows:
            if row["status"] == "PASSED":
                groups.setdefault(row["gate"], []).append(row["elapsed_ms"])
        return {
            gate: {"count": len(latencies), "p50_ms": statistics.median(latencies),
                   "p95_ms": sorted(latencies)[(95 * len(latencies) + 99) // 100 - 1]}
            for gate, latencies in sorted(groups.items())
        }


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def enter(machine, state, action):
    action()
    return machine.wait_for_state(state, timeout=180)


def cleanup_failed_create(client, error):
    if error.code != "PROVISIONING_FAILED":
        return
    machine_id = error.machine_id
    require(machine_id and re.fullmatch(r"[a-f0-9]{32}", machine_id),
            "provisioning failure did not identify an allocated machine")
    machine = client.machines.get(machine_id)
    require(machine.id == machine_id and machine.value["state"] == "FAILED",
            "cannot confirm the failed machine for cleanup")
    enter(machine, "DESTROYED", machine.destroy)


def confirm_isolation(other, machine_id):
    try:
        other.machines.get(machine_id)
    except RuntimeErrorResponse as error:
        require(error.status == 404, "cross-tenant access did not return 404")
        return
    raise RuntimeError("another tenant could inspect the qualification machine")


def checked_exec(machine, command):
    result = machine.exec(command, timeout=30)
    require(result.exit_code == 0, "guest command failed")
    return result


def check_network(machine, fixture):
    checked_exec(machine, "command -v curl >/dev/null")
    for name, expected in (("allow", True), ("deny", False)):
        for target in fixture[name]:
            result = machine.exec(
                "curl --noproxy '*' --proto '=http,https' --silent --output /dev/null "
                "--connect-timeout 3 --max-time 6 -- " + shlex.quote(target), timeout=9
            )
            if expected:
                require(result.exit_code == 0, "the allowed network fixture was unreachable")
            else:
                require(result.exit_code in (7, 28), "the denied network fixture accepted a connection")


def exercise(client, other, args, evidence, number):
    key = str(uuid.uuid4())
    resource = {"cpu": args.cpu, "memory_mb": args.memory, "disk_gb": args.disk}
    marker = ("qualification-marker-" + key).encode()
    suffix = "." + str(number)
    gate = "workspace-qualification" + suffix
    machine = None

    def create():
        return client.machines.create(args.template, resource, True, key)

    def check_same_machine():
        replay = create()
        require(replay.id == machine.id, "creation returned a different machine for the same key")

    def check_output():
        result = checked_exec(machine, "printf qualification-ready")
        require(result.stdout == "qualification-ready", "unexpected execution output")

    def check_download(data):
        require(machine.download(gate) == data, "workspace contents differ")

    try:
        machine = evidence.measure("create", create)
        evidence.measure("guest_readiness", lambda: machine.wait_for_state("RUNNING", timeout=180))
        evidence.measure("idempotent_create", check_same_machine)
        if other:
            evidence.measure("tenant_boundary", lambda: confirm_isolation(other, machine.id))
        evidence.measure("guest_execution", check_output)
        if args.network:
            evidence.measure("network_fixture", lambda: check_network(machine, args.network))
        evidence.measure("upload", lambda: machine.upload(gate, marker))
        evidence.measure("download", lambda: check_download(marker))
        if args.resize_to:
            def resize():
                def filesystem_bytes():
                    output = checked_exec(machine, "df -B1 --output=size /").stdout.strip()
                    return int(output.rpartition("\n")[2])

                original_size = filesystem_bytes()
                result = machine.resize_disk(args.resize_to)
                require(result["resources"]["disk_gb"] == args.resize_to, "allocation did not increase")
                value = checked_exec(machine, "cat /sys/class/block/vda/size").stdout.strip()
                require(int(value) * 512 >= args.resize_to << 30, "guest block size did not increase")
                require(filesystem_bytes() > original_size, "guest root filesystem did not grow")
            evidence.measure("live_disk_growth", resize)
        evidence.measure("stop", lambda: enter(machine, "STOPPED", machine.stop))
        checkpoint = evidence.measure("checkpoint", machine.checkpoint)
        backup = evidence.measure("backup", machine.backup) if args.backups else None
        evidence.measure("persistent_start", lambda: enter(machine, "RUNNING", machine.start))
        evidence.measure("persistent_data", lambda: check_download(marker))
        machine.upload(gate, b"new contents")
        enter(machine, "STOPPED", machine.stop)
        evidence.measure("checkpoint_restore", lambda: machine.restore(checkpoint["id"]))
        enter(machine, "RUNNING", machine.start)
        evidence.measure("restored_checkpoint_data", lambda: check_download(marker))
        if backup:
            machine.upload(gate, b"replace before encrypted restore")
            enter(machine, "STOPPED", machine.stop)
            evidence.measure("backup_restore", lambda: machine.restore_backup(backup["id"]))
            enter(machine, "RUNNING", machine.start)
            evidence.measure("restored_backup_data", lambda: check_download(marker))
        restart_key = str(uuid.uuid4())
        evidence.measure("restart", lambda: enter(machine, "RUNNING", lambda: machine.restart(restart_key)))
        machine.restart(restart_key)
        evidence.measure("restart_data", lambda: check_download(marker))
        return True
    except RuntimeErrorResponse as error:
        if machine is None and error.code == "PROVISIONING_FAILED":
            try:
                evidence.measure("destroy_failed_create", lambda: cleanup_failed_create(client, error))
            except Exception:
                pass
        return False
    except Exception as error:
        evidence.record("iteration_failure", time.perf_counter_ns(), "FAILED", type(error).__name__)
        return False
    finally:
        if machine is not None:
            try:
                evidence.measure("destroy", lambda: enter(machine, "DESTROYED", machine.destroy))
            except Exception:
                pass


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--socket", default="/run/agent-runtime/host.sock")
    parser.add_argument("--template", default="default")
    parser.add_argument("--cpu", type=int, default=1)
    parser.add_argument("--memory", type=int, default=256)
    parser.add_argument("--disk", type=int, default=2)
    parser.add_argument("--resize-to", type=int)
    parser.add_argument("--backups", action="store_true")
    parser.add_argument("--network-fixture", type=Path, help="JSON allow and deny lists of approved IP-literal HTTP(S) fixtures")
    parser.add_argument("--iterations", type=int, default=3)
    parser.add_argument("--parallel", type=int, default=1)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if not Path(args.socket).is_absolute() or args.iterations < 1 or not 1 <= args.parallel <= args.iterations:
        parser.error("use an absolute Unix socket and valid iteration and concurrency counts")
    if args.resize_to is not None and args.resize_to <= args.disk:
        parser.error("--resize-to must exceed the initial disk size")
    args.network = None
    if args.network_fixture:
        import ipaddress
        try:
            fixture = json.loads(args.network_fixture.read_text())
            require(isinstance(fixture, dict) and set(fixture) == {"allow", "deny"}, "expected allow and deny")
            for targets in fixture.values():
                require(isinstance(targets, list) and 1 <= len(targets) <= 16, "expected 1–16 URLs per category")
                for target in targets:
                    url = urlsplit(target)
                    require(url.scheme in ("http", "https") and not url.username and not url.password and not url.query
                            and not url.fragment and url.hostname and len(target) <= 512, "invalid fixture URL")
                    ipaddress.ip_address(url.hostname)
            require(not set(fixture["allow"]) & set(fixture["deny"]), "fixture URLs must be distinct")
            args.network = fixture
        except (AttributeError, TypeError, ValueError, OSError, RuntimeError) as error:
            parser.error(str(error))
    key = os.getenv("RUNSTEAD_API_KEY") or os.getenv("AGENT_RUNTIME_API_KEY")
    if not key:
        parser.error("set RUNSTEAD_API_KEY")
    url = "unix://" + args.socket
    client = Client(key, url)
    other_key = os.getenv("RUNSTEAD_TEST_OTHER_KEY") or os.getenv("AGENT_RUNTIME_TEST_OTHER_KEY")
    other = Client(other_key, url) if other_key else None
    evidence = Evidence()
    initial_identity = client.request("GET", "/version")
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.parallel) as pool:
        passed = list(pool.map(lambda number: exercise(client, other, args, evidence, number), range(args.iterations)))
    observed_version = None
    try:
        observed_version = evidence.measure("runtime_api_version", lambda: client.request("GET", "/version"))
    except Exception:
        pass
    result = {
        "observed_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "runtime_identity": observed_version,
        "observed_environment": {"kernel": platform.release(), "architecture": platform.machine(),
                                 "runtime_api_version": observed_version},
        "configuration": {"template": args.template, "cpu": args.cpu, "memory_mb": args.memory, "disk_gb": args.disk,
                          "iterations": args.iterations, "parallel": args.parallel, "resize_to": args.resize_to},
        "unrequested_gates": [gate for gate, enabled in [
            ("tenant_boundary", other is not None), ("encrypted_backup", args.backups),
            ("live_disk_growth", args.resize_to is not None),
            ("network_fixture", args.network is not None),
        ] if not enabled],
        "passed_iterations": sum(passed), "measurements": evidence.rows, "summary": evidence.summary(),
    }
    if initial_identity != observed_version:
        evidence.record("runtime_identity_stable", time.perf_counter_ns(), "FAILED", "runtime changed during qualification")
    with args.output.open("x", encoding="utf-8") as output:
        json.dump(result, output, indent=2)
        output.write("\n")
    return 0 if all(passed) and not evidence.failures else 1


if __name__ == "__main__":
    raise SystemExit(main())
