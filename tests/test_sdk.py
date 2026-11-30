from contextlib import contextmanager
import io
import os
import unittest
from unittest.mock import patch

from runstead import Client, RuntimeErrorResponse


class SDKTests(unittest.TestCase):
    def test_legacy_import_shares_runstead_client(self):
        import agent_runtime
        import runstead

        self.assertIs(agent_runtime, runstead)
        self.assertIs(agent_runtime.Client, Client)
        self.assertIs(agent_runtime.RuntimeErrorResponse, RuntimeErrorResponse)

    def test_runstead_credentials_and_legacy_fallback(self):
        cases = [
            ({"RUNSTEAD_API_KEY": "new-token"}, "new-token"),
            ({"AGENT_RUNTIME_API_KEY": "legacy-token"}, "legacy-token"),
            ({"RUNSTEAD_API_KEY": "new-token", "AGENT_RUNTIME_API_KEY": "legacy-token"}, "new-token"),
        ]
        for environment, expected in cases:
            with self.subTest(environment=environment), patch.dict(os.environ, environment, clear=True):
                self.assertEqual(Client().api_key, expected)
                self.assertEqual(Client("explicit-token").api_key, "explicit-token")

    def test_transient_get_retry_and_no_mutation_retry(self):
        client = Client("fixture", read_retries=1)
        calls = []

        @contextmanager
        def response(method, path, body, key):
            calls.append((method, path))
            if len(calls) == 1 or method == "POST":
                raise RuntimeErrorResponse(503, '{"code":"BUSY","request_id":"fixture-id"}')
            yield io.BytesIO(b'{"machines":[]}')

        with patch.object(client, "_response", response), patch("runstead.time.sleep"):
            self.assertEqual(client.request("GET", "/machines"), {"machines": []})
            with self.assertRaises(RuntimeErrorResponse) as error:
                client.request("POST", "/machines", {})
        self.assertEqual([method for method, _ in calls], ["GET", "GET", "POST"])
        self.assertEqual(error.exception.code, "BUSY")
        self.assertEqual(error.exception.request_id, "fixture-id")

    def test_list_follows_cursor(self):
        client = Client("fixture")
        with patch.object(client, "request", side_effect=[
            {"machines": [{"id": "alpha"}], "next_cursor": "alpha"},
            {"machines": [{"id": "beta"}], "next_cursor": ""},
        ]) as request:
            self.assertEqual([machine.id for machine in client.machines.list()], ["alpha", "beta"])
        self.assertIn("after=alpha", request.call_args.args[1])

    def test_stream_requires_exit(self):
        client = Client("fixture")

        @contextmanager
        def response(method, path):
            yield io.BytesIO(b'{"type":"output","stdout":"data"}\n')

        with patch.object(client, "_response", response):
            with self.assertRaisesRegex(RuntimeError, "before an exit result"):
                list(client._stream("/example"))
