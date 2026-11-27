import hashlib
import json
import os
from pathlib import Path
import struct
import subprocess
import tempfile
import unittest

from scripts.build_qualification_guest import build_ext4, posix_acl_entries


class GuestImageTests(unittest.TestCase):
    def test_profiles_pack_a_real_ext4_filesystem(self):
        with tempfile.TemporaryDirectory(prefix="runtime-rootfs-") as work:
            root = Path(work) / "root"
            for filename in ("sbin/init", "usr/local/bin/guest-agent", "usr/sbin/resize2fs", "usr/bin/python3", "usr/bin/node"):
                path = root / filename
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("#!/bin/sh\nexit 0\n")
                path.chmod(0o755)
            unit = root / "etc/systemd/system/agent-runtime-guest.service"
            wants = unit.parent / "multi-user.target.wants"
            wants.mkdir(parents=True)
            unit.write_text("[Service]\nExecStart=/usr/local/bin/guest-agent\n")
            (wants / unit.name).symlink_to("../" + unit.name)
            for profile in ("base", "python", "node"):
                with self.subTest(profile=profile):
                    image = Path(work) / (profile + ".ext4")
                    args = ("bash", "scripts/build_guest_rootfs.sh", "--profile", profile, "--output", image,
                            "--root-directory", root, "--image-version", "0.1.0", "--size-mib", "64")
                    result = subprocess.run(args, check=True, text=True, capture_output=True, timeout=30)
                    self.assertIn("Pass 5", result.stdout)
                    info = json.loads(image.with_suffix(".ext4.json").read_text())
                    with image.open("rb") as data:
                        self.assertEqual(info["rootfs"]["sha256"], hashlib.file_digest(data, "sha256").hexdigest())
                    self.assertEqual(info["boot_verification"], "BLOCKED_INFRASTRUCTURE")
                    contents = subprocess.run(("debugfs", "-R", "stat /usr/local/bin/guest-agent", image),
                                              capture_output=True, text=True, check=True, timeout=5)
                    self.assertIn("Type: regular", contents.stdout)
                    existing = subprocess.run(args, capture_output=True, timeout=5)
                    self.assertNotEqual(existing.returncode, 0)

    def test_ext4_independent_trees_produce_identical_bytes(self):
        unspecified_id = 0xFFFFFFFF
        acl = struct.pack("<I", 2) + b"".join(struct.pack("<HHI", *entry) for entry in (
            (0x01, 7, unspecified_id), (0x02, 5, 1000), (0x04, 5, unspecified_id),
            (0x08, 5, 4), (0x10, 5, unspecified_id), (0x20, 5, unspecified_id),
        ))
        capability = struct.pack("<IIIII", 0x02000000, 0x012C00CF, 0, 0, 0)
        with tempfile.TemporaryDirectory(prefix="runtime-ext4-repro-") as scratch:
            root = Path(scratch)
            settings = json.loads(Path("images/qualification/inputs.lock.json").read_text())["filesystem"]
            settings["size_mib"] = 64
            hashes = []
            for index in (1, 2):
                work = root / str(index)
                tree = work / "tree"
                tree.mkdir(parents=True)
                payload = tree / "payload"
                payload.write_bytes(b"test image contents\n")
                os.utime(payload, (1600000000 + index, 1600000000 + index))
                (tree / "alias").symlink_to(payload.name)
                os.link(payload, tree / "hardlink")
                (tree / "journal").mkdir()
                image = work / "rootfs.ext4"
                attrs = (
                    ("/payload", "user.qualification-fixture", b"attribute\x00value"),
                    ("/payload", "security.capability", capability),
                    ("/journal", "system.posix_acl_access", acl),
                    ("/journal", "system.posix_acl_default", acl),
                )
                build_ext4(tree, image, settings, 1795478400, work, attrs)
                self.assertEqual(posix_acl_entries((work / "attribute-2.verify").read_bytes()), [
                    (0x01, 7, None), (0x02, 5, 1000), (0x04, 5, None),
                    (0x08, 5, 4), (0x10, 5, None), (0x20, 5, None),
                ])
                with image.open("rb") as data:
                    hashes.append(hashlib.file_digest(data, "sha256").hexdigest())
            self.assertEqual(*hashes)
