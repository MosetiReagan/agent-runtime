# Runtime CLI

Source implemented; compilation only, no functional/infrastructure qualification.
`RUNSTEAD_API_KEY` must contain the actual random key (server stores SHA256).
`RUNSTEAD_URL` defaults to unix:///run/agent-runtime/host.sock. Remote URLs
require HTTPS; HTTP is accepted only for loopback TLS-proxy development.

```
runstead machines create python 1 512 1
runstead machines list
runstead machines inspect MACHINE_ID
runstead machines stop MACHINE_ID
runstead checkpoints create MACHINE_ID
runstead checkpoints restore MACHINE_ID CHECKPOINT_ID
runstead machines start MACHINE_ID
runstead exec MACHINE_ID python3 --version
runstead files upload MACHINE_ID ./local.txt workspace.txt
runstead files download MACHINE_ID workspace.txt ./new-local.txt
runstead files list MACHINE_ID /
runstead files delete MACHINE_ID workspace.txt
runstead machines delete MACHINE_ID
runstead nodes list
```

Exec uses NDJSON streaming and returns the guest exit status. Upload/download
limits are 8 MiB. Downloads refuse to overwrite an existing local file. Checkpoint
create/restore require STOPPED state and now serialize with lifecycle operations.
Machine creation uses a generated idempotency key per CLI invocation; retrying a
new invocation is a new operation. Cross-invocation key selection is not added yet.
Commands are examples, not executed acceptance evidence. Network access is absent
until routed policy integration is completed and guest connectivity is tested.
