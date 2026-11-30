#!/usr/bin/env python3
"""M0 preflight and opt-in transport proof against an operator-started jailed VMM.

No download, host process launch, cgroup/network/firewall change or container
fallback. A full run uses existing dedicated jail sockets and stages no artifacts.
An unqualified/missing host returns BLOCKED, never a simulated boot success.
"""
import argparse
import fcntl
import hashlib
import http.client
import json
import os
import pathlib
import secrets
import shutil
import socket
import stat
import time


class UnixHTTP(http.client.HTTPConnection):
    def __init__(self, path):
        super().__init__("localhost", timeout=3)
        self.path = str(path)

    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self.sock.settimeout(3)
        self.sock.connect(self.path)


def sha256(path):
    digest = hashlib.sha256()
    with open(path, "rb") as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def read_line(conn, maximum=128):
    data = bytearray()
    while len(data) < maximum:
        part = conn.recv(1)
        if not part:
            raise ConnectionError("unexpected EOF")
        data.extend(part)
        if part == b"\n":
            return bytes(data)
    raise ValueError("line exceeds limit")


def exact_read(conn, size):
    data = bytearray()
    while len(data) < size:
        part = conn.recv(size - len(data))
        if not part:
            raise ConnectionError("unexpected EOF")
        data.extend(part)
    return bytes(data)


def kvm_probe():
    fd = os.open("/dev/kvm", os.O_RDWR | os.O_CLOEXEC)
    try:
        if not stat.S_ISCHR(os.fstat(fd).st_mode):
            raise ValueError("/dev/kvm is not a character device")
        if fcntl.ioctl(fd, 0xAE00, 0) != 12:
            raise ValueError("unsupported KVM API")
        vm = fcntl.ioctl(fd, 0xAE01, 0)
        os.close(vm)
    finally:
        os.close(fd)


def put(api_socket, endpoint, payload):
    conn = UnixHTTP(api_socket)
    try:
        conn.request("PUT", endpoint, json.dumps(payload), {"Content-Type": "application/json"})
        response = conn.getresponse()
        body = response.read(65537)
        if len(body) > 65536:
            raise ValueError("oversized VMM API response")
        if response.status != 204:
            raise RuntimeError(f"{endpoint}: HTTP {response.status}: {body[:2048]!r}")
    finally:
        conn.close()


def prove(args):
    report = {
        "schema_version": 1,
        "observed_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "status": "BLOCKED",
        "guest_boot": "BLOCKED",
        "host_guest_transport": "BLOCKED",
        "jailer_enforcement": "BLOCKED",
        "network_isolation": "NOT_RUN",
        "scope": "boot-and-transport-only",
        "cleanup": "OPERATOR_REQUIRED",
        "checks": [],
    }

    def record(name, status, detail):
        report["checks"].append({"name": name, "status": status, "detail": detail})

    try:
        kvm_probe()
        record("kvm", "VERIFIED", "KVM API 12; empty VM descriptor created and closed")
    except (OSError, ValueError) as error:
        record("kvm", "BLOCKED", str(error))
    for tool in ("firecracker", "jailer"):
        path = shutil.which(tool)
        record(tool, "IMPLEMENTED" if path else "BLOCKED", path or "binary not in PATH; nothing installed")
    if not args.boot:
        record("boot", "BLOCKED", "preflight only; dedicated operator-launched Jailer and trusted image required")
        return report
    if any(c["status"] == "BLOCKED" for c in report["checks"]):
        return report
    required = (args.api_socket, args.vsock_socket, args.staged_kernel, args.staged_rootfs,
                args.kernel_sha256, args.rootfs_sha256, args.confirm_dedicated_jailed_vmm)
    if not all(required):
        record("boot", "BLOCKED", "missing dedicated jailed VMM confirmation, socket paths or trusted staged artifacts/hashes")
        return report
    try:
        if not args.jail_root:
            raise ValueError("--jail-root is required to identify the actual boot paths")
        jail = pathlib.Path(args.jail_root).resolve(strict=True)
        # The operator's trusted artifact manifest must independently authenticate
        # these digests. Hashing alone does not prove publisher provenance.
        for label, path, expected, boot_path in (("kernel", args.staged_kernel, args.kernel_sha256, "kernel"),
                                                ("rootfs", args.staged_rootfs, args.rootfs_sha256, "rootfs.ext4")):
            actual_path = jail / boot_path
            if actual_path.is_symlink() or pathlib.Path(path).resolve(strict=True) != actual_path:
                raise ValueError(f"{label}: supplied artifact is not the jailer-visible boot path")
            if len(expected) != 64 or any(c not in "0123456789abcdefABCDEF" for c in expected):
                raise ValueError(f"{label}: invalid SHA256")
            actual = sha256(actual_path)
            if actual != expected.lower():
                raise ValueError(f"{label}: SHA256 mismatch")
            record(label + "_staged_digest_match", "VERIFIED", {"sha256": actual, "host_path": str(actual_path),
                                                               "jail_path": "/" + boot_path})
        for path in (args.api_socket, args.vsock_socket):
            if len(os.fsencode(str(path))) >= 108:
                raise ValueError("Unix socket path too long")
        start = time.monotonic()
        put(args.api_socket, "/machine-config", {"vcpu_count": 1, "mem_size_mib": 256})
        put(args.api_socket, "/boot-source", {
            "kernel_image_path": "/kernel", "boot_args": "console=ttyS0 reboot=k panic=1 pci=off root=/dev/vda rw init=/sbin/init"})
        put(args.api_socket, "/drives/rootfs", {"drive_id": "rootfs", "path_on_host": "/rootfs.ext4", "is_root_device": True, "is_read_only": False})
        put(args.api_socket, "/vsock", {"guest_cid": 3, "uds_path": "/vsock.sock"})
        put(args.api_socket, "/actions", {"action_type": "InstanceStart"})
        # Random challenge prevents a fixed canned response from satisfying readiness.
        # This is diagnostic transport readiness, not production authentication.
        token = b"agent-runtime-proof-v1 " + secrets.token_hex(16).encode() + b"\n"
        deadline = time.monotonic() + args.timeout
        last = "no reply"
        while time.monotonic() < deadline:
            try:
                with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as conn:
                    conn.settimeout(min(2, max(0.01, deadline - time.monotonic())))
                    conn.connect(str(args.vsock_socket))
                    conn.sendall(b"CONNECT 1024\n")
                    ack = read_line(conn)
                    parts = ack.strip().split()
                    if len(parts) != 2 or parts[0] != b"OK" or not parts[1].isdigit():
                        raise ValueError("invalid vsock acknowledgement")
                    conn.sendall(token)
                    if exact_read(conn, len(token)) != token:
                        raise ValueError("guest challenge echo mismatch")
                report.update(status="BOOT_AND_TRANSPORT_VERIFIED", guest_boot="VERIFIED", host_guest_transport="VERIFIED")
                report["readiness_elapsed_seconds"] = time.monotonic() - start
                record("vsock", "VERIFIED", "random versioned challenge echoed exactly by guest")
                break
            except (OSError, ValueError, ConnectionError) as error:
                last = str(error)
                time.sleep(0.1)
        else:
            raise TimeoutError("guest vsock readiness deadline: " + last)
    except (OSError, ValueError, RuntimeError, TimeoutError) as error:
        report["status"] = "FAILED"
        record("boot", "FAILED", str(error))
    # This tool does not own the externally launched process. It does not signal
    # it or claim resource cleanup; the operator must perform documented cleanup.
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", default=".artifacts/firecracker-proof.json")
    parser.add_argument("--boot", action="store_true")
    parser.add_argument("--confirm-dedicated-jailed-vmm", action="store_true")
    parser.add_argument("--api-socket")
    parser.add_argument("--vsock-socket")
    parser.add_argument("--staged-kernel")
    parser.add_argument("--staged-rootfs")
    parser.add_argument("--jail-root", help="actual chroot of the dedicated operator-started VMM")
    parser.add_argument("--kernel-sha256")
    parser.add_argument("--rootfs-sha256")
    parser.add_argument("--timeout", type=float, default=45)
    args = parser.parse_args()
    if not 1 <= args.timeout <= 300:
        parser.error("timeout must be between 1 and 300 seconds")
    report = prove(args)
    path = pathlib.Path(args.output)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps(report, indent=2))
    return 0 if report["status"] == "BOOT_AND_TRANSPORT_VERIFIED" else 2 if report["status"] == "BLOCKED" else 1


if __name__ == "__main__":
    raise SystemExit(main())
