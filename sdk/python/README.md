# Runstead Python SDK

The Python package provides an authenticated client for machine lifecycle, guest command execution, file transfer, checkpoints, and backups. It supports local Unix sockets and HTTPS APIs and requires Python 3.10 or later.

Install from the repository:

    python3 -m venv .venv
    . .venv/bin/activate
    python -m pip install ./sdk/python

Configure RUNSTEAD_API_KEY with the tenant key registered on the host. The default endpoint is unix:///run/agent-runtime/host.sock. Pass base_url to Client when using another Unix socket or an HTTPS gateway.

    from runstead import Client

    client = Client()
    machine = client.machines.create(
        template="default",
        resources={"cpu": 1, "memory_mb": 512, "disk_gb": 2},
        persistence=True,
    )

    try:
        machine.wait_for_state("RUNNING")
        result = machine.exec("uname -m")
        print(result.stdout)
        machine.upload("hello.txt", b"Hello from Runstead!\n")
        print(machine.download("hello.txt").decode())
    finally:
        machine.destroy()

See the [Python workflow example](../../examples/python_workflow.py) and [API reference](../../docs/api/API_REFERENCE.md) for more operations. Do not put API keys in source code or public logs.
