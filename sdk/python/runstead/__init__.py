"""Runstead client over HTTP or a local Unix socket."""

from __future__ import annotations

import base64
import http.client
import json
import os
import socket
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from contextlib import contextmanager
from collections.abc import Iterator, Mapping
from dataclasses import dataclass
from typing import Any, TypedDict

_MAX_RESPONSE = 12 * 1024 * 1024
_MAX_STREAM_LINE = _MAX_RESPONSE


class RuntimeErrorResponse(Exception):
    def __init__(self, status: int, body: str):
        super().__init__(f"runtime HTTP {status}: {body}")
        self.status, self.body = status, body
        self.code: str | None = None
        self.request_id: str | None = None
        self.machine_id: str | None = None
        try:
            error = json.loads(body)
        except ValueError:
            return
        if isinstance(error, dict):
            self.code, self.request_id = error.get("code"), error.get("request_id")
            if isinstance(error.get("machine_id"), str):
                self.machine_id = error["machine_id"]


class Resources(TypedDict):
    cpu: int
    memory_mb: int
    disk_gb: int


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, request, file, code, message, headers, target):
        return None


class Client:
    def __init__(self, api_key: str | None = None, base_url: str = "unix:///run/agent-runtime/host.sock",
                 timeout: float = 310, read_retries: int = 1):
        if timeout <= 0 or not 0 <= read_retries <= 3:
            raise ValueError("expected a positive timeout and 0–3 read retries")
        self.read_retries = read_retries
        self.api_key = (api_key or os.environ.get("RUNSTEAD_API_KEY")
                        or os.environ.get("AGENT_RUNTIME_API_KEY", ""))
        if not self.api_key or len(self.api_key) > 256 or "\r" in self.api_key or "\n" in self.api_key:
            raise ValueError("api_key required")
        parsed = urllib.parse.urlparse(base_url)
        if parsed.username is not None or parsed.query or parsed.fragment:
            raise ValueError("invalid runtime endpoint")
        if parsed.scheme == "unix":
            if parsed.netloc or not os.path.isabs(parsed.path):
                raise ValueError("absolute Unix socket path required")
            self._socket_path = parsed.path
        elif parsed.hostname and (
            parsed.scheme == "https"
            or (parsed.scheme == "http" and parsed.hostname in ("127.0.0.1", "localhost", "::1"))
        ):
            self._socket_path = None
        else:
            raise ValueError("remote API requires HTTPS")
        self.base_url, self.timeout = base_url.rstrip("/"), timeout
        self.machines = Machines(self)
        self._opener = urllib.request.build_opener(_NoRedirect())

    @contextmanager
    def _response(self, method, path, payload=None, key=None):
        headers = {"Authorization": "Bearer " + self.api_key, "Content-Type": "application/json"}
        if key:
            headers["Idempotency-Key"] = key
        data = None if payload is None else json.dumps(payload).encode()
        if self._socket_path is not None:
            sock_path, timeout = self._socket_path, self.timeout

            class UnixHTTP(http.client.HTTPConnection):
                def connect(inner):
                    inner.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
                    inner.sock.settimeout(timeout)
                    inner.sock.connect(sock_path)

            conn = UnixHTTP("localhost", timeout=self.timeout)
            try:
                conn.request(method, "/v1" + path, body=data, headers=headers)
                response = conn.getresponse()
                if not 200 <= response.status < 300:
                    raise RuntimeErrorResponse(response.status, response.read(65536).decode(errors="replace"))
                yield response
            finally:
                conn.close()
            return
        request = urllib.request.Request(self.base_url + "/v1" + path, data=data, headers=headers, method=method)
        try:
            response = self._opener.open(request, timeout=self.timeout)
        except urllib.error.HTTPError as error:
            with error:
                raise RuntimeErrorResponse(error.code, error.read(65536).decode(errors="replace")) from error
        with response:
            yield response

    def request(self, method: str, path: str, payload: Any = None, key: str | None = None, raw: bool = False) -> Any:
        retries = self.read_retries if method.upper() == "GET" else 0
        for attempt in range(retries + 1):
            try:
                with self._response(method, path, payload, key) as response:
                    maximum = 8 * 1024 * 1024 if raw else _MAX_RESPONSE
                    body = response.read(maximum + 1)
                break
            except RuntimeErrorResponse as error:
                if attempt == retries or error.status not in (502, 503, 504):
                    raise
            except (OSError, http.client.HTTPException):
                if attempt == retries:
                    raise
            time.sleep(0.1 * 2 ** attempt)
        if len(body) > maximum:
            raise ValueError("response exceeds SDK limit")
        return body if raw else json.loads(body) if body else None

    def images(self):
        return self.request("GET", "/images")

    def usage(self):
        return self.request("GET", "/usage")

    def _stream(self, path):
        with self._response("GET", path) as response:
            while True:
                line = response.readline(_MAX_STREAM_LINE + 1)
                if not line:
                    raise RuntimeError("execution stream ended before an exit result")
                if len(line) > _MAX_STREAM_LINE or not line.endswith(b"\n"):
                    raise ValueError("oversized or incomplete execution stream event")
                event = json.loads(line)
                if not isinstance(event, dict) or event.get("type") not in ("output", "exit"):
                    raise ValueError("invalid execution stream event")
                if event["type"] == "output":
                    if not any(isinstance(event.get(name), str) for name in ("stdout", "stderr")) or any(
                        name in event and not isinstance(event[name], str) for name in ("stdout", "stderr")
                    ):
                        raise ValueError("invalid execution output event")
                    event.setdefault("stdout", "")
                    event.setdefault("stderr", "")
                elif (event.get("state") not in ("COMPLETED", "CANCELLED")
                      or type(event.get("exit_code")) is not int or type(event.get("truncated")) is not bool):
                    raise ValueError("invalid execution exit event")
                yield event
                if event["type"] == "exit":
                    return


class Machines:
    def __init__(self, client: Client):
        self.client = client

    def create(self, template: str, resources: Resources, persistence: bool = True,
               idempotency_key: str | None = None, ports: list[dict[str, Any]] | None = None, *,
               discard_disk_on_stop: bool = False) -> Machine:
        payload = {"template": template, "resources": resources, "persistence": persistence, "ports": ports or []}
        if discard_disk_on_stop:
            payload.update(persistence=False, discard_disk_on_stop=True)
        value = self.client.request(
            "POST", "/machines", payload,
            idempotency_key or str(uuid.uuid4()),
        )
        return Machine(self.client, value)

    def list_page(self, limit: int = 100, after: str | None = None) -> tuple[list[Machine], str]:
        query = {"limit": str(limit)}
        if after is not None:
            query["after"] = after
        result = self.client.request("GET", "/machines?" + urllib.parse.urlencode(query))
        return [Machine(self.client, record) for record in result["machines"]], result.get("next_cursor", "")

    def list(self) -> list[Machine]:
        machines = []
        cursor = ""
        while True:
            page, next_cursor = self.list_page(after=cursor or None)
            machines.extend(page)
            if not next_cursor:
                return machines
            if not isinstance(next_cursor, str) or next_cursor <= cursor or not page:
                raise ValueError("invalid machine list cursor")
            cursor = next_cursor

    def get(self, machine_id: str) -> Machine:
        return Machine(self.client, self.client.request("GET", "/machines/" + _quote(machine_id)))


def _quote(value):
    return urllib.parse.quote(value, safe="")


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
    def __init__(self, client: Client, value: dict[str, Any]):
        self.client, self.value, self.id = client, value, value["id"]

    @property
    def path(self):
        return "/machines/" + _quote(self.id)

    def stop(self, idempotency_key=None):
        return self.client.request("POST", self.path + "/stop", key=idempotency_key)

    def start(self, idempotency_key=None):
        return self.client.request("POST", self.path + "/start", key=idempotency_key)

    def restart(self, idempotency_key=None):
        return self.client.request("POST", self.path + "/restart", key=idempotency_key)

    def destroy(self, idempotency_key=None):
        return self.client.request("DELETE", self.path, key=idempotency_key)

    def operations(self):
        return self.client.request("GET", self.path + "/operations")["operations"]

    def resize_disk(self, disk_gb, idempotency_key=None):
        return self.client.request("PATCH", self.path + "/disk", {"disk_gb": disk_gb}, key=idempotency_key)

    def wait_for_state(self, state, timeout=115):
        deadline = time.monotonic() + timeout
        while True:
            self.value = self.client.request("GET", self.path)
            if self.value["state"] == state:
                return self
            if self.value["state"] == "FAILED":
                raise RuntimeError("machine entered FAILED state")
            if time.monotonic() >= deadline:
                raise TimeoutError(f"machine did not enter {state}")
            time.sleep(0.5)

    def start_execution(self, command: str, timeout: int = 60, env: Mapping[str, str] | None = None,
                        working_directory: str = "") -> dict[str, Any]:
        return self.client.request("POST", self.path + "/exec", {
            "command": command, "timeout_seconds": timeout, "env": dict(env or {}),
            "working_directory": working_directory,
        })

    def exec(self, command: str, timeout: int = 60, env: Mapping[str, str] | None = None,
             working_directory: str = "") -> ExecutionResult:
        value = self.start_execution(command, timeout, env, working_directory)
        deadline = time.monotonic() + timeout + 10
        while value["state"] == "RUNNING":
            if time.monotonic() > deadline:
                raise TimeoutError("execution polling deadline")
            time.sleep(0.1)
            value = self.execution(value["id"])
        return ExecutionResult(**value)

    def exec_stream(self, command: str, timeout: int = 60, env: Mapping[str, str] | None = None,
                    working_directory: str = "") -> Iterator[dict[str, Any]]:
        value = self.start_execution(command, timeout, env, working_directory)
        yield from self.stream_execution(value["id"])

    def _execution_path(self, execution_id):
        return self.path + "/executions/" + _quote(execution_id)

    def stream_execution(self, execution_id):
        return self.client._stream(self._execution_path(execution_id) + "/stream")

    def execution(self, execution_id):
        return self.client.request("GET", self._execution_path(execution_id))

    def cancel(self, execution_id):
        return self.client.request("POST", self._execution_path(execution_id) + "/cancel", {})

    def _file_path(self, path):
        return self.path + "/files?" + urllib.parse.urlencode({"path": path})

    def upload(self, path, data):
        if len(data) > 8 * 1024 * 1024:
            raise ValueError("upload exceeds 8 MiB")
        return self.client.request("POST", self._file_path(path), {"content_base64": base64.b64encode(data).decode()})

    def download(self, path: str) -> bytes:
        return self.client.request("GET", self._file_path(path), raw=True)

    def list_files(self, path="/"):
        return self.client.request("GET", self._file_path(path))["files"]

    def delete_file(self, path):
        return self.client.request("DELETE", self._file_path(path))

    def checkpoint(self):
        return self.client.request("POST", self.path + "/checkpoints", {})

    def checkpoints(self):
        return self.client.request("GET", self.path + "/checkpoints")

    def restore(self, checkpoint_id):
        return self.client.request("POST", self.path + "/checkpoints/" + _quote(checkpoint_id) + "/restore", {})

    def delete_checkpoint(self, checkpoint_id: str) -> dict[str, str]:
        return self.client.request("DELETE", self.path + "/checkpoints/" + _quote(checkpoint_id))

    def backup(self):
        return self.client.request("POST", self.path + "/backups")

    def backups(self):
        return self.client.request("GET", self.path + "/backups")

    def restore_backup(self, backup_id, source_machine=None):
        path = self.path + "/backups/" + _quote(backup_id) + "/restore"
        if source_machine is not None:
            path += "?" + urllib.parse.urlencode({"source_machine": source_machine})
        return self.client.request("POST", path)
