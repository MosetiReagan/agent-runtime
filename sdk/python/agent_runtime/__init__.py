"""Experimental dependency-free runtime SDK; no infrastructure qualification implied."""
import base64
import http.client
import socket
import json
import os
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from dataclasses import dataclass

class RuntimeErrorResponse(Exception):
    def __init__(self, status, body):
        super().__init__(f"runtime HTTP {status}: {body}")
        self.status, self.body = status, body

class Client:
    def __init__(self, api_key=None, base_url="unix:///run/agent-runtime/host.sock", timeout=310):
        self.api_key = api_key or os.environ.get("AGENT_RUNTIME_API_KEY", "")
        if not self.api_key:
            raise ValueError("api_key required")
        parsed = urllib.parse.urlparse(base_url)
        if parsed.scheme not in ("https", "unix") and parsed.hostname not in ("127.0.0.1", "localhost", "::1"):
            raise ValueError("remote API requires HTTPS")
        self.base_url, self.timeout = base_url.rstrip("/"), timeout
        self.machines = Machines(self)
    def request(self, method, path, payload=None, key=None, raw=False):
        headers = {"Authorization": "Bearer " + self.api_key, "Content-Type": "application/json"}
        if key: headers["Idempotency-Key"] = key
        data = None if payload is None else json.dumps(payload).encode()
        if self.base_url.startswith("unix://"):
            sock_path = urllib.parse.urlparse(self.base_url).path
            class UnixHTTP(http.client.HTTPConnection):
                def connect(inner):
                    inner.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
                    inner.sock.settimeout(self.timeout)
                    inner.sock.connect(sock_path)
            conn = UnixHTTP("localhost", timeout=self.timeout)
            try:
                conn.request(method, "/v1" + path, body=data, headers=headers)
                response = conn.getresponse()
                body = response.read(12 * 1024 * 1024 + 1)
                if len(body) > 12 * 1024 * 1024: raise ValueError("response exceeds SDK limit")
                if response.status >= 400: raise RuntimeErrorResponse(response.status, body[:65536].decode(errors="replace"))
                return body if raw else json.loads(body)
            finally:
                conn.close()
        request = urllib.request.Request(self.base_url + "/v1" + path, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(request, timeout=self.timeout) as response:
                body = response.read(12 * 1024 * 1024 + 1)
                if len(body) > 12 * 1024 * 1024: raise ValueError("response exceeds SDK limit")
                return body if raw else json.loads(body)
        except urllib.error.HTTPError as error:
            raise RuntimeErrorResponse(error.code, error.read(65536).decode(errors="replace")) from error
class Machines:
    def __init__(self, client): self.client = client
    def create(self, template, resources, persistence=True, idempotency_key=None):
        value = self.client.request("POST", "/machines", {"template": template, "resources": resources, "persistence": persistence}, idempotency_key or str(uuid.uuid4()))
        return Machine(self.client, value)
    def list(self): return [Machine(self.client, v) for v in self.client.request("GET", "/machines")["machines"]]
    def get(self, machine_id): return Machine(self.client, self.client.request("GET", "/machines/" + urllib.parse.quote(machine_id, safe="")))
@dataclass
class ExecutionResult:
    id: str
    state: str
    stdout: str
    stderr: str
    exit_code: int
    truncated: bool = False
    error: str = ""
class Machine:
    def __init__(self, client, value): self.client, self.value, self.id = client, value, value["id"]
    @property
    def path(self): return "/machines/" + urllib.parse.quote(self.id, safe="")
    def stop(self): return self.client.request("POST", self.path + "/stop", {})
    def start(self): return self.client.request("POST", self.path + "/start", {})
    def restart(self): return self.client.request("POST", self.path + "/restart", {})
    def destroy(self): return self.client.request("DELETE", self.path)
    def exec(self, command, timeout=60, env=None, working_directory=""):
        value = self.client.request("POST", self.path + "/exec", {"command": command, "timeout_seconds": timeout, "env": env or {}, "working_directory": working_directory})
        deadline = time.monotonic() + timeout + 10
        while value["state"] == "RUNNING":
            if time.monotonic() > deadline: raise TimeoutError("execution polling deadline")
            time.sleep(0.1)
            value = self.execution(value["id"])
        return ExecutionResult(**value)
    def execution(self, execution_id): return self.client.request("GET", self.path + "/executions/" + urllib.parse.quote(execution_id, safe=""))
    def cancel(self, execution_id): return self.client.request("POST", self.path + "/executions/" + urllib.parse.quote(execution_id, safe="") + "/cancel", {})
    def upload(self, path, data):
        if len(data) > 8 * 1024 * 1024: raise ValueError("upload exceeds 8 MiB")
        return self.client.request("POST", self.path + "/files?" + urllib.parse.urlencode({"path": path}), {"content_base64": base64.b64encode(data).decode()})
    def download(self, path): return self.client.request("GET", self.path + "/files?" + urllib.parse.urlencode({"path": path}), raw=True)
    def delete_file(self, path): return self.client.request("DELETE", self.path + "/files?" + urllib.parse.urlencode({"path": path}))
    def checkpoint(self): return self.client.request("POST", self.path + "/checkpoints", {})
    def checkpoints(self): return self.client.request("GET", self.path + "/checkpoints")
    def restore(self, checkpoint_id): return self.client.request("POST", self.path + "/checkpoints/" + urllib.parse.quote(checkpoint_id, safe="") + "/restore", {})
