import unittest
import pathlib
import tempfile

from scripts.qualify_host import process_start, verify_chroot


class HostQualificationTests(unittest.TestCase):
    def test_chroot_uses_directory_object_identity(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            expected = root / "jail"
            expected.mkdir()
            alias = root / "kernel-root-link"
            alias.symlink_to(expected, target_is_directory=True)
            identity = verify_chroot(alias, expected)
            self.assertEqual(identity["inode"], expected.stat().st_ino)
            wrong = root / "different-root"
            wrong.mkdir()
            with self.assertRaises(RuntimeError):
                verify_chroot(alias, wrong)

    def test_parse_process_start_preserves_position(self):
        fields = ["S", *["0"] * 18, "12345", "0"]
        self.assertEqual(process_start("123 (name with ) parentheses) " + " ".join(fields)), 12345)

    def test_exited_process_has_no_valid_identity(self):
        for value in ("malformed", "123 (guest) Z " + "0 " * 23):
            with self.assertRaises(ValueError):
                process_start(value)
