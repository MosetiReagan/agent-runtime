#!/usr/bin/env python3
"""Measure real guest operations on an explicitly authorized dedicated host."""

import argparse
import concurrent.futures
import hashlib
import json
import os
from pathlib import Path
import platform
import statistics
import sys
import threading
import time
import uuid

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "sdk/python"))
from runstead import Client, RuntimeErrorResponse
from qualify_runtime import cleanup_failed_create


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--socket", required=True)
    parser.add_argument("--template", default="default")
    parser.add_argument("--iterations", type=int, default=10)
    parser.add_argument("--parallel", type=int, default=1)
    parser.add_argument("--payload-bytes", type=int, default=1024 * 1024)
    parser.add_argument("--backups", action="store_true")
    parser.add_argument("--confirm-dedicated-host", action="store_true")
    parser.add_argument("--host-profile", type=Path, required=True, help="operator hardware/storage/network and artifact identity JSON")
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if not args.confirm_dedicated_host or not Path(args.socket).is_absolute():
        parser.error("explicit dedicated-host confirmation and an absolute socket are required")
    if not 1 <= args.parallel <= args.iterations <= 1000 or not 1 <= args.payload_bytes <= 8 * 1024 * 1024:
        parser.error("use 1..1000 iterations, valid concurrency, and payloads up to 8 MiB")
    profile = json.loads(args.host_profile.read_text())
    if any(not profile.get(key) for key in ("cpu_model", "memory_bytes", "storage", "network", "cache_state", "subject")):
        parser.error("host profile must identify CPU, memory, storage, network and release subject")
    client = Client(base_url="unix://" + args.socket, read_retries=0)
    identity = client.request("GET", "/version")
    if (identity.get("executable_sha256") != profile["subject"]["artifacts"]["runtime"] or
            identity.get("source_commit") != profile["subject"]["source_commit"] or identity.get("source_dirty") != "false"):
        parser.error("running runtime does not match the clean host-profile release identity")
    rows, errors = [], []
    lock = threading.Lock()
    active, peak = 0, 0
    payload = bytes((index % 251 for index in range(args.payload_bytes)))
    payload_hash = hashlib.sha256(payload).hexdigest()

    def measure(iteration, name, fn, size=None):
        began = time.perf_counter()
        status = "FAILED"
        value = None
        try:
            value = fn()
            status = "PASSED"
            return value
        finally:
            seconds = time.perf_counter() - began
            row = {"iteration": iteration, "operation": name, "status": status, "seconds": seconds}
            count = size(value) if callable(size) and status == "PASSED" else size if not callable(size) else None
            if count is not None:
                row.update(bytes=count, bytes_per_second=count / seconds if seconds else None)
            with lock:
                rows.append(row)

    def exercise(index):
        nonlocal active, peak
        machine = None
        began = time.perf_counter()
        try:
            machine = measure(index, "provision_request", lambda: client.machines.create(args.template, {"cpu": 1, "memory_mb": 256, "disk_gb": 2}))
            with lock:
                active += 1
                peak = max(peak, active)
            measure(index, "provision_to_running", lambda: machine.wait_for_state("RUNNING", timeout=180))
            result = measure(index, "guest_command", lambda: machine.exec("printf runstead-benchmark", timeout=30))
            if result.exit_code != 0 or result.stdout != "runstead-benchmark":
                raise ValueError("guest command result differs")
            with lock:
                rows.append({"iteration": index, "operation": "time_to_first_command", "status": "PASSED", "seconds": time.perf_counter() - began})
            measure(index, "upload", lambda: machine.upload("benchmark-payload", payload), len(payload))

            def verify_data():
                if hashlib.sha256(machine.download("benchmark-payload")).hexdigest() != payload_hash:
                    raise ValueError("guest data differs")

            measure(index, "download", verify_data, len(payload))
            measure(index, "stop", lambda: (machine.stop(), machine.wait_for_state("STOPPED")))
            checkpoint = measure(index, "checkpoint", machine.checkpoint, lambda value: value["size"])
            if args.backups:
                backup = measure(index, "encrypted_backup", machine.backup, lambda value: value["size_bytes"])
                measure(index, "backup_restore", lambda: machine.restore_backup(backup["id"]), backup["size_bytes"])
            measure(index, "checkpoint_restore", lambda: machine.restore(checkpoint["id"]), checkpoint["size"])
            measure(index, "persistent_start", lambda: (machine.start(), machine.wait_for_state("RUNNING", timeout=180)))
            measure(index, "restored_data", verify_data, len(payload))
            measure(index, "checkpoint_delete", lambda: machine.delete_checkpoint(checkpoint["id"]))
        except Exception as error:
            if machine is None and isinstance(error, RuntimeErrorResponse):
                try:
                    measure(index, "failed_create_cleanup", lambda: cleanup_failed_create(client, error))
                except Exception as cleanup_error:
                    with lock:
                        errors.append({"iteration": index, "cleanup_error": type(cleanup_error).__name__})
            with lock:
                errors.append({"iteration": index, "error": type(error).__name__})
        finally:
            if machine is not None:
                try:
                    measure(index, "destroy", lambda: (machine.destroy(), machine.wait_for_state("DESTROYED", timeout=120)))
                except Exception as error:
                    with lock:
                        errors.append({"iteration": index, "cleanup_error": type(error).__name__})
                with lock:
                    active -= 1

    with concurrent.futures.ThreadPoolExecutor(max_workers=args.parallel) as executor:
        list(executor.map(exercise, range(args.iterations)))
    if client.request("GET", "/version") != identity:
        errors.append({"error": "runtime changed during benchmark"})
    grouped = {}
    for row in rows:
        if row["status"] == "PASSED":
            grouped.setdefault(row["operation"], []).append(row["seconds"])
    summary = {name: {"count": len(values), "p50_seconds": statistics.median(values),
                      "p95_seconds": sorted(values)[(95 * len(values) + 99) // 100 - 1]} for name, values in grouped.items()}
    result = {"status": "FAILED" if errors else "PASSED", "observed_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
              "host_profile": profile, "kernel": platform.release(), "architecture": platform.machine(), "runtime_identity": identity,
              "configuration": {"iterations": args.iterations, "parallel": args.parallel, "payload_bytes": args.payload_bytes, "template": args.template},
              "peak_live_workspaces": peak, "measurements": rows, "errors": errors, "summary": summary,
              "excluded": ["warm-pool-provisioning-not-implemented", "physical-storage-throughput", "cross-host-recovery", "independent-reproduction"]}
    with args.output.open("x") as output:
        json.dump(result, output, indent=2)
        output.write("\n")
    print(json.dumps({"status": result["status"], "summary": summary, "errors": errors}, indent=2))
    return int(bool(errors))


if __name__ == "__main__":
    raise SystemExit(main())
