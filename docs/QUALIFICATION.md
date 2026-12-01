# Software and deployment qualification

Runstead separates software verification from host and deployment qualification. The make verify suite checks source, SDKs, packaging, and simulated workflows. A passing result does not prove guest boot, workload isolation, networking, or hosted recovery.

## Qualification profiles

| Profile | Scope |
| --- | --- |
| local | Machine lifecycle, persistent data, checkpoint restore, host resource limits, process recovery, and cleanup |
| routed | Local checks plus guest network allow/deny behavior and network resource cleanup |
| hosted | Routed checks plus tenant isolation, encrypted backup restore, and recovery after external source fencing |

A result applies only to the exact source revision, runtime binary, guest inputs, and profile that were tested. Rebuilding any artifact requires a new qualification run. The evaluator checks declared hashes, timestamps, named checks, and the expected subject; it cannot prove that a submitted report was honestly produced.

## Run a local qualification

Only run these probes on a dedicated test host. They create and destroy guests; the recovery probe deliberately stops a VMM created by the test. Do not run them against production workloads.

Prepare the host and follow [hardware requirements](deployment/HARDWARE_REQUIREMENTS.md) and [self-hosted deployment](deployment/SELF_HOSTED.md). Install the runtime built from a clean, committed checkout; qualification rejects dirty source identity. Set RUNTIME_VERIFY_KVM=1 only for this dedicated host. Store output in a private directory that does not already contain these files.

    install -d -m 0700 /protected/evidence
    export RUNTIME_VERIFY_KVM=1
    read -rsp 'Qualification tenant key: ' RUNSTEAD_API_KEY
    printf '\n'
    export RUNSTEAD_API_KEY
    socket=/run/agent-runtime/host.sock
    jail_root=/var/lib/agent-runtime/jails
    evidence=/protected/evidence

Run the lifecycle, resource-enforcement, and process-recovery probes:

    python3 scripts/qualify_runtime.py --socket "$socket" --iterations 3 --parallel 1 --output "$evidence/runtime.json"
    python3 scripts/qualify_host.py resources --jail-root "$jail_root" --socket "$socket" --output "$evidence/resources.json"
    python3 scripts/qualify_host.py recovery --jail-root "$jail_root" --socket "$socket" --output "$evidence/recovery.json"

Assemble the reports using the same protected host configuration and CLI binary used for the test:

    python3 scripts/assemble_qualification.py \
      --runtime "$evidence/runtime.json" \
      --resources "$evidence/resources.json" \
      --recovery "$evidence/recovery.json" \
      --node-config /etc/agent-runtime/host.json \
      --cli /usr/bin/runstead \
      --output "$evidence/profile.json" \
      --profile local

Evaluate that profile against an independently approved artifact manifest:

    python3 scripts/qualification.py \
      --evidence "$evidence/profile.json" \
      --manifest /protected/manifest.json \
      --profile local \
      --output "$evidence/verdict.json"

## Routed and hosted profiles

For routed qualification, pass a reviewed fixture to qualify_runtime.py with --network-fixture. It must use approved IP-literal HTTP(S) endpoints served by controlled allow and deny listeners. The assembly also requires a same-subject operator observation confirming network cleanup.

For hosted qualification, load a second authorized test tenant key without echoing it or placing it in shell history:

    read -rsp 'Second test tenant key: ' RUNSTEAD_TEST_OTHER_KEY
    printf '\n'
    export RUNSTEAD_TEST_OTHER_KEY

Also pass --backups to qualify_runtime.py. Hosted recovery requires an independently recorded observation for the exact artifact subject that confirms external source fencing, recovery of the same machine ID, and marker verification. Supply same-subject operator observations to assemble_qualification.py with --supplement. The assembler does not create or infer these observations.

A supplemental report has an observed_at timestamp, the same source_commit and artifact hashes as the assembled profile, and a checks array. A network_cleanup check must have status PASSED and list exactly the removed namespace, tap, routes, nftables, conntrack, and lease resources. A hosted_recovery check must have status PASSED and set source_fenced, same_machine_id, and marker_verified to true. Each check should point to protected operator evidence.

For strict verification, configure the verifier with fresh evidence, the approved manifest, the matching host-agent binary, and the profile:

    export RUNTIME_VERIFY_REQUIRE_INFRA=1
    export RUNTIME_VERIFY_EVIDENCE="$evidence/profile.json"
    export RUNTIME_VERIFY_MANIFEST=/protected/manifest.json
    export RUNTIME_VERIFY_RELEASE_BINARY=/protected/bin/host-agent
    export RUNTIME_VERIFY_PROFILE=local
    make verify

The evidence must match the expected source and artifact identities. Missing, malformed, stale, or mismatched evidence fails the strict gate. Never infer routed or hosted qualification from a local-profile result. Keep raw reports and logs in protected operator storage instead of committing host-specific output to the repository.
