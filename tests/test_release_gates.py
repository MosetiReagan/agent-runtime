import copy
import datetime
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from scripts import qualification, verify


class ReleaseGateTests(unittest.TestCase):
    def setUp(self):
        self.now = datetime.datetime(2026, 11, 30, tzinfo=datetime.timezone.utc)
        self.manifest = {"source_commit": "a" * 40, "artifacts": {name: "b" * 64 for name in qualification.ARTIFACTS}}
        self.evidence = {"schema_version": 1, "profile": "routed", "subject": copy.deepcopy(self.manifest),
                         "observed_at": self.now.isoformat(), "host": {"kernel": "6.8", "architecture": "x86_64", "profile": "dedicated-kvm"},
                         "tools": {"firecracker": "v1.18.0", "jailer": "v1.18.0"},
                         "checks": [{"name": name, "status": "PASSED", "evidence": "operator-log.json#" + name}
                                    for name in qualification.PROFILES["routed"]]}

    def verdict(self):
        return qualification.evaluate(self.evidence, self.manifest, "routed", now=self.now)["status"]

    def test_complete_bound_evidence_passes(self):
        self.assertEqual(self.verdict(), "QUALIFIED")

    def test_each_missing_or_blocked_gate_fails(self):
        original = copy.deepcopy(self.evidence)
        for name in qualification.PROFILES["routed"]:
            for status in (None, "BLOCKED", "NOT_RUN", "FAILED"):
                self.evidence = copy.deepcopy(original)
                self.evidence["checks"] = [row for row in self.evidence["checks"] if row["name"] != name]
                if status:
                    self.evidence["checks"].append({"name": name, "status": status, "evidence": "log"})
                with self.subTest(name=name, status=status):
                    self.assertEqual(self.verdict(), "FAILED")

    def test_stale_future_or_naive_timestamp_fails(self):
        for value in ("2026-11-28T00:00:00Z", "2026-12-01T00:00:00Z", "2026-11-30T00:00:00", None):
            self.evidence["observed_at"] = value
            self.assertEqual(self.verdict(), "FAILED")

    def test_every_artifact_and_commit_must_match(self):
        for name in qualification.ARTIFACTS:
            self.evidence["subject"] = copy.deepcopy(self.manifest)
            self.evidence["subject"]["artifacts"][name] = "c" * 64
            self.assertEqual(self.verdict(), "FAILED")
        self.evidence["subject"] = copy.deepcopy(self.manifest)
        self.evidence["subject"]["source_commit"] = "c" * 40
        self.assertEqual(self.verdict(), "FAILED")

    def test_narrow_proof_or_malformed_payload_cannot_qualify(self):
        for value in ({"status": "BOOT_AND_TRANSPORT_VERIFIED"}, [], None, {"schema_version": 1}, "bad"):
            self.assertEqual(qualification.evaluate(value, self.manifest, "routed", now=self.now)["status"], "FAILED")

    def test_duplicate_checks_fail(self):
        self.evidence["checks"].append(self.evidence["checks"][0])
        self.assertEqual(self.verdict(), "FAILED")

    def test_duplicate_json_keys_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "bad.json"
            path.write_text('{"schema_version": 1, "schema_version": 1}')
            with self.assertRaises(ValueError):
                qualification.load_json(path)

    def test_software_success_is_explicit_and_strict_mode_fails(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(verify, "ROOT", Path(tmp)):
            report = verify.Verification("all")
            report.record("unit", "PASSED")
            report.record("kvm", "NOT_RUN")
            self.assertEqual(report.report(), 0)
            self.assertEqual(json.loads((report.directory / "report.json").read_text())["status"], "SOFTWARE_VERIFIED")
            report.require_infra = True
            self.assertEqual(report.report(), 2)


if __name__ == "__main__":
    unittest.main()
