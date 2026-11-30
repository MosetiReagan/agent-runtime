import json
import os
from pathlib import Path
import subprocess
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest.mock import patch

from scripts import benchmark_api

ROOT = Path(__file__).resolve().parents[1]


class ScriptSecurityTests(unittest.TestCase):
    def test_authenticated_benchmark_never_follows_a_redirect(self):
        received = []
        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                received.append(self.path)
                self.send_response(302 if self.path == "/start" else 200)
                self.send_header("Location", "/destination")
                self.end_headers()
            def log_message(self, *args):
                pass
        server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        worker = threading.Thread(target=server.serve_forever, daemon=True)
        worker.start()
        try:
            with tempfile.TemporaryDirectory() as tmp, patch.dict(os.environ, RUNSTEAD_API_KEY="fixture"):
                output = Path(tmp) / "report.json"
                with patch("sys.argv", ["benchmark_api.py", "--url", f"http://127.0.0.1:{server.server_port}/start",
                                         "--samples", "1", "--output", str(output)]):
                    self.assertEqual(benchmark_api.main(), 1)
                self.assertEqual(json.loads(output.read_text())["successful"], 0)
            self.assertEqual(received, ["/start"])
        finally:
            server.shutdown()
            server.server_close()
            worker.join()

    def test_migrations_sort_numerically_and_reject_empty_directory(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "migrations_with_underscores"
            path.mkdir()
            command = ["bash", str(ROOT / "scripts/migrate.sh"), "plan", "fixture", str(path)]
            empty = subprocess.run(command, capture_output=True, text=True)
            self.assertNotEqual(empty.returncode, 0)
            self.assertIn("no migration files", empty.stderr)
            for name in ("1000_later.sql", "999_earlier.sql"):
                (path / name).write_text("SELECT 1;\n")
            ordered = subprocess.run(command, capture_output=True, text=True, check=True).stdout
            self.assertLess(ordered.index("999_earlier.sql"), ordered.index("1000_later.sql"))
