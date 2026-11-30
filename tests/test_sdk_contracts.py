from contextlib import contextmanager
import io
import json
from pathlib import Path
import unittest
from unittest.mock import patch

from runstead import Client, RuntimeErrorResponse

FIXTURE = json.loads((Path(__file__).resolve().parents[1] / "sdk/contracts/behavior.json").read_text())


class SharedClientContractTests(unittest.TestCase):
    def test_shared_stream_contracts(self):
        client = Client("fixture")
        for case in FIXTURE["streams"]:
            @contextmanager
            def response(method, path):
                yield io.BytesIO(case["data"].encode())
            with self.subTest(name=case["name"]), patch.object(client, "_response", response):
                if case["valid"]:
                    events = list(client._stream("/stream"))
                    self.assertEqual("".join(e.get("stdout", "") for e in events), case["stdout"])
                else:
                    with self.assertRaises((ValueError, RuntimeError)):
                        list(client._stream("/stream"))

    def test_structured_error(self):
        error = RuntimeErrorResponse(409, json.dumps(FIXTURE["error"]))
        self.assertEqual((error.code, error.request_id, error.machine_id), ("TENANT_QUOTA", "fixture-request", "fixture-machine"))

    def test_oversized_download_and_pagination_failure(self):
        client = Client("fixture")
        @contextmanager
        def response(*args):
            yield io.BytesIO(b"x" * (8 * 1024 * 1024 + 1))
        with patch.object(client, "_response", response), self.assertRaises(ValueError):
            client.request("GET", "/files", raw=True)
        with patch.object(client, "request", return_value={"machines": [], "next_cursor": "a"}), self.assertRaises(ValueError):
            client.machines.list()


if __name__ == "__main__":
    unittest.main()
