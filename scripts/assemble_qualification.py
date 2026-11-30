#!/usr/bin/env python3
"""Assemble profile evidence from real host probes and a verified node manifest.

Run on the dedicated host. Supplemental cleanup/fenced-recovery observations must
come from a trusted operator and identify exactly the same subject. This tool
never converts historical evidence to a new source or artifact identity.
"""

import argparse
import datetime
import hashlib
import json
from pathlib import Path
import subprocess

from qualification import PROFILES, evaluate, load_json, valid_subject


def require(value, message):
    if not value:
        raise ValueError(message)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("runtime", "resources", "recovery", "node-config", "cli", "output"):
        parser.add_argument("--" + name, required=True, type=Path)
    parser.add_argument("--profile", choices=PROFILES, required=True)
    parser.add_argument("--supplement", type=Path, help="same-subject network cleanup and hosted recovery observations")
    args = parser.parse_args()
    try:
        runtime, resources, recovery = [load_json(path) for path in (args.runtime, args.resources, args.recovery)]
        identity = runtime["runtime_identity"]
        require(identity["source_dirty"] == "false", "runtime must be built from a clean exact revision")
        require(resources["runtime_identity"] == identity == recovery["runtime_identity"], "host probes identify different running binaries")
        require(resources["status"] == recovery["status"] == "PASSED", "host probes did not pass")
        require(resources["check"] == "resources" and recovery["check"] == "recovery", "incorrect host probe modes")
        require(resources["seccomp"] == recovery["seccomp"] == "filter" and resources["chroot"] and recovery["chroot"], "missing jail enforcement")
        require(resources["cleanup"] == recovery["cleanup"] == "destroyed", "host cleanup did not complete")
        config = load_json(args.node_config)["backend"]
        template = runtime["configuration"]["template"]
        image = config if template == "default" else config.get("templates", {})[template]
        manifest_path = Path(image["manifest"])
        publisher = image.get("artifact_publisher", config.get("artifact_publisher"))
        signature = image.get("manifest_signature", config.get("manifest_signature"))
        require(publisher and signature and config.get("release_lock"), "a signed, locked image configuration is required")
        subprocess.run([str(args.cli), "artifacts", "verify", "--manifest", str(manifest_path), "--public-key", publisher,
                        "--signature", signature, "--release-lock", config["release_lock"], "--json"], check=True, timeout=120,
                       stdout=subprocess.DEVNULL)
        manifest = load_json(manifest_path)
        artifacts = {"runtime": identity["executable_sha256"]}
        for name, target in (("kernel", "guest_kernel"), ("rootfs", "guest_rootfs"), ("firecracker", "firecracker"), ("jailer", "jailer")):
            entry = manifest["artifacts"][name]
            with open(entry["path"], "rb") as source:
                actual = hashlib.file_digest(source, "sha256").hexdigest()
            require(actual == entry["sha256"], name + " differs from its verified manifest")
            artifacts[target] = actual
        require(resources["firecracker_sha256"] == recovery["firecracker_sha256"] == artifacts["firecracker"], "executed VMM differs from the release input")
        subject = {"source_commit": identity["source_commit"], "artifacts": artifacts}
        valid_subject(subject)
        measurements = runtime["measurements"]
        require(measurements and all(row["status"] == "PASSED" for row in measurements), "a runtime measurement failed")
        iterations = runtime["configuration"]["iterations"]
        require(type(iterations) is int and iterations > 0 and runtime["passed_iterations"] == iterations, "not every runtime iteration passed")

        def measured(name):
            require(sum(row["gate"] == name for row in measurements) == iterations, "missing runtime measurements: " + name)

        for name in ("create", "guest_readiness", "guest_execution", "persistent_start", "persistent_data", "checkpoint_restore",
                     "restored_checkpoint_data", "restart", "restart_data", "destroy"):
            measured(name)
        checks = [{"name": name, "status": "PASSED", "evidence": str(path)} for name, path in (
            ("lifecycle", args.runtime), ("jailer_enforcement", args.resources), ("cgroup_resources", args.resources),
            ("process_recovery", args.recovery), ("cleanup", args.runtime))]
        observed = [runtime["observed_at"], resources["observed_at"], recovery["observed_at"]]
        if args.profile in ("routed", "hosted"):
            measured("network_fixture")
            checks.append({"name": "network_enforcement", "status": "PASSED", "evidence": str(args.runtime)})
        if args.profile == "hosted":
            for name in ("tenant_boundary", "backup_restore", "restored_backup_data"):
                measured(name)
            checks.extend({"name": name, "status": "PASSED", "evidence": str(args.runtime)} for name in ("tenant_isolation", "backup_restore"))
        if args.supplement:
            supplement = load_json(args.supplement)
            require(supplement["subject"] == subject, "supplement belongs to different artifacts")
            require(all(check["status"] == "PASSED" for check in supplement["checks"]), "supplemental observation failed")
            allowed = {"network_cleanup", "hosted_recovery"}
            for check in supplement["checks"]:
                require(check["name"] in allowed, "unexpected supplemental check")
                if check["name"] == "network_cleanup":
                    require(set(check["removed"]) == {"namespace", "tap", "routes", "nftables", "conntrack", "lease"}, "network cleanup is incomplete")
                if check["name"] == "hosted_recovery":
                    require(check.get("source_fenced") is True and check.get("same_machine_id") is True and check.get("marker_verified") is True,
                            "fenced recovery observation is incomplete")
                checks.append(check)
            observed.append(supplement["observed_at"])
        tools = {}
        for name in ("firecracker", "jailer"):
            tools[name] = subprocess.check_output([manifest["artifacts"][name]["path"], "--version"], text=True, timeout=5).strip()
        report = {"schema_version": 1, "profile": args.profile, "subject": subject, "observed_at": min(datetime.datetime.fromisoformat(value.replace("Z", "+00:00")) for value in observed).isoformat(),
                  "host": dict(resources["host"], profile=args.profile), "tools": tools, "checks": checks,
                  "node_config_sha256": hashlib.sha256(args.node_config.read_bytes()).hexdigest()}
        verdict = evaluate(report, subject, args.profile)
        require(verdict["status"] == "QUALIFIED", "; ".join(verdict["errors"]))
        with args.output.open("x") as output:
            json.dump(report, output, indent=2)
            output.write("\n")
        print(json.dumps(verdict, indent=2))
        return 0
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as error:
        parser.exit(1, "Qualification assembly failed: " + str(error) + "\n")


if __name__ == "__main__":
    raise SystemExit(main())
