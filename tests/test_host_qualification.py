import unittest

from scripts.qualify_host import process_start


class HostQualificationTests(unittest.TestCase):
    def test_parse_process_start_preserves_position(self):
        fields = ["S", *["0"] * 18, "12345", "0"]
        self.assertEqual(process_start("123 (name with ) parentheses) " + " ".join(fields)), 12345)

    def test_exited_process_has_no_valid_identity(self):
        for value in ("malformed", "123 (guest) Z " + "0 " * 23):
            with self.assertRaises(ValueError):
                process_start(value)
