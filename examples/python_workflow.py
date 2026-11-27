from agent_runtime import Client
client = Client()
machine = client.machines.create(template="python", resources={"cpu": 1, "memory_mb": 512, "disk_gb": 1}, persistence=True)
try:
    print(machine.exec("python3 --version").stdout)
    machine.upload("example.txt", b"persistent guest data\n")
    machine.stop()
    checkpoint = machine.checkpoint()
    machine.restore(checkpoint["id"])
    machine.start()
    print(machine.download("example.txt").decode())
finally:
    machine.destroy()
