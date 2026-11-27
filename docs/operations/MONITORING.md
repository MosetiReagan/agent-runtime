# Monitoring

The runtime exposes authenticated Prometheus metrics at `GET /metrics`.
The supervisor reports API totals and errors, requests in flight, process
uptime, machine state counts, transitions, reserved CPU, memory and disk, and
cumulative machine running time. The control plane exposes its request metrics
to the administrator. An administrator can check its SQL schema at
`GET /v1/readiness`. `GET /v1/health` reports process health.

Both daemons support an optional OpenTelemetry HTTP trace endpoint. Use HTTPS
for a remote receiver.

```json
{"trace":{"endpoint":"http://127.0.0.1:4318","service":"host-agent","sample_per_thousand":100}}
```

Routes are grouped by operation and traces exclude commands, credentials, raw
queries and tenant identifiers. Trace export is bounded and tracks dropped
records. The root supervisor writes durable mutation receipts to the protected
`audit_log`, or to `audit.jsonl` in the local metadata directory. Control-plane
enrollment, role changes, key revocation and lifecycle events use the SQL audit
table. Route local audit files and structured service logs through the operator's
retention and access policy.
