import hashlib
import json
from pathlib import Path
import subprocess
import tempfile
import unittest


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
