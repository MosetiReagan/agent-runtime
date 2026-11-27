# Runtime CLI

Source implemented; compilation only, no functional/infrastructure qualification.
`AGENT_RUNTIME_API_KEY` must contain the actual random key (server stores SHA256).
`AGENT_RUNTIME_URL` defaults to unix:///run/agent-runtime/host.sock. Remote URLs
require HTTPS; HTTP is accepted only for loopback TLS-proxy development.

```
agent-runtime machines create python 1 512 1
agent-runtime machines list
agent-runtime machines inspect MACHINE_ID
agent-runtime machines stop MACHINE_ID
agent-runtime checkpoints create MACHINE_ID
agent-runtime checkpoints restore MACHINE_ID CHECKPOINT_ID
agent-runtime machines start MACHINE_ID
agent-runtime exec MACHINE_ID python3 --version
agent-runtime files upload MACHINE_ID ./local.txt workspace.txt
agent-runtime files download MACHINE_ID workspace.txt ./new-local.txt
agent-runtime files list MACHINE_ID /
agent-runtime files delete MACHINE_ID workspace.txt
agent-runtime machines delete MACHINE_ID
agent-runtime nodes list
```

Exec uses NDJSON streaming and returns the guest exit status. Upload/download
limits are 8 MiB. Downloads refuse to overwrite an existing local file. Checkpoint
create/restore require STOPPED state and now serialize with lifecycle operations.
Machine creation uses a generated idempotency key per CLI invocation; retrying a
new invocation is a new operation. Cross-invocation key selection is not added yet.
Commands are examples, not executed acceptance evidence. Network access is absent
until routed policy integration is completed and guest connectivity is tested.
