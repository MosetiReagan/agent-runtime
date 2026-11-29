"""Run the SDK and CLI against the private simulated-backend fixture."""

import json
import os
from pathlib import Path
import tempfile
import subprocess
import sys

from agent_runtime import Client, RuntimeErrorResponse

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from scripts.qualify_runtime import cleanup_failed_create


def cli(*args):
    return json.loads(subprocess.check_output([sys.argv[1], *args], timeout=10))


def expect_http(status, operation):
    try:
        operation()
    except RuntimeErrorResponse as error:
        assert error.status == status, error
        assert error.request_id, error
        return error
    else:
        raise AssertionError(f"expected HTTP {status}")


def main():
    endpoint = os.environ["AGENT_RUNTIME_URL"]
    client = Client(base_url=endpoint, timeout=10)
    second_tenant = Client(os.environ["AGENT_RUNTIME_TEST_OTHER_KEY"], endpoint, timeout=10)
    resources = {"cpu": 1, "memory_mb": 256, "disk_gb": 1}
    machine = client.machines.create("default", resources, idempotency_key="fixture-create")
    assert client.machines.create("default", resources, idempotency_key="fixture-create").id == machine.id
    assert client.machines.get(machine.id).value["state"] == "RUNNING"
    result = subprocess.run([sys.argv[1], "exec", machine.id, "printf", "verified"],
                           capture_output=True, text=True, timeout=20)
    assert result.returncode == 0 and result.stdout == "verified" and not result.stderr, result
    with tempfile.TemporaryDirectory(prefix="runtime-cli-files-") as temp:
        source = Path(temp) / "source.bin"
        destination = Path(temp) / "download.bin"
        source.write_bytes(b"CLI binary file payload\x00\xff")
        subprocess.run([sys.argv[1], "files", "upload", machine.id, str(source), "cli-file.bin"],
                       check=True, capture_output=True, timeout=20)
        subprocess.run([sys.argv[1], "files", "download", machine.id, "cli-file.bin", str(destination)],
                       check=True, capture_output=True, timeout=20)
        assert destination.read_bytes() == source.read_bytes()
    expect_http(404, lambda: second_tenant.machines.get(machine.id))
    expect_http(401, lambda: Client("invalid", endpoint, timeout=3).machines.get(machine.id))
    expect_http(400, lambda: client.machines.list_page(0))
    expect_http(405, lambda: client.request("PUT", machine.path + "/exec", {}))
    other = cli("machines", "create", "default", "1", "256", "1")
    page, cursor = client.machines.list_page(1)
    last, end = client.machines.list_page(1, cursor)
    assert cursor and not end and {page[0].id, last[0].id} == {machine.id, other["id"]}
    assert {item["id"] for item in cli("machines", "list")["machines"]} == {machine.id, other["id"]}

    def create_failed_fixture():
        return client.machines.create("failed-create-fixture", resources, idempotency_key="fixture-failed-create")

    failure = expect_http(409, create_failed_fixture)
    assert failure.code == "PROVISIONING_FAILED" and failure.machine_id
    assert expect_http(409, create_failed_fixture).machine_id == failure.machine_id
    assert client.machines.get(failure.machine_id).value["state"] == "FAILED"
    denied = expect_http(404, lambda: second_tenant.machines.get(failure.machine_id))
    assert denied.machine_id is None
    cleanup_failed_create(client, failure)
    assert client.machines.get(failure.machine_id).value["state"] == "DESTROYED"

    result = machine.exec("printf verified")
    assert result.exit_code == 0 and result.stdout == "verified"
    events = list(machine.exec_stream("printf first; sleep 0.15; printf second"))
    assert events[-1]["type"] == "exit" and events[-1]["exit_code"] == 0
    assert "".join(event["stdout"] for event in events[:-1]) == "firstsecond"
    started = machine.start_execution("sleep 30")
    machine.cancel(started["id"])
    assert list(machine.stream_execution(started["id"]))[-1]["state"] == "CANCELLED"
    expired = machine.start_execution("sleep 30", timeout=1)
    assert list(machine.stream_execution(expired["id"]))[-1]["state"] == "CANCELLED"

    marker = b"persistent fixture payload"
    machine.upload("disk.bin", marker)
    assert machine.download("disk.bin") == marker
    assert any(item["name"] == "disk.bin" for item in machine.list_files())
    expect_http(409, machine.checkpoint)
    assert machine.stop()["state"] == "STOPPED"
    checkpoint = machine.checkpoint()
    assert checkpoint["kind"] == "filesystem"
    assert machine.start()["state"] == "RUNNING"
    assert machine.download("disk.bin") == marker
    machine.upload("disk.bin", b"overwritten fixture")
    machine.stop()
    machine.restore(checkpoint["id"])
    assert cli("checkpoints", "delete", machine.id, checkpoint["id"])["status"] == "deleted"
    assert not machine.checkpoints()["checkpoints"]
    machine.start()
    assert machine.download("disk.bin") == marker
    machine.delete_file("disk.bin")
    expect_http(404, lambda: machine.download("disk.bin"))
    assert machine.destroy()["state"] == "DESTROYED"
    assert cli("machines", "delete", other["id"])["state"] == "DESTROYED"
    disposable = client.machines.create("default", resources, discard_disk_on_stop=True)
    disposable.upload("disk.bin", b"disposable fixture")
    disposable.stop()
    disposable.start()
    expect_http(404, lambda: disposable.download("disk.bin"))
    assert disposable.destroy()["state"] == "DESTROYED"
    print("SDK and CLI lifecycle, streaming execution, binary file transfer, failed-create cleanup, checkpoint, pagination, disk policy and tenant checks passed")


if __name__ == "__main__":
    main()
