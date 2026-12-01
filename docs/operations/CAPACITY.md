# Control-plane capacity

The control plane uses five independent traffic classes: tenant requests,
node heartbeats/jobs, administrators, relayed guest streams and background
maintenance. Each class has an admission slot budget and a PostgreSQL pool with
the same maximum size. A rejected request is never queued and returns
`ADMISSION_LIMITED` with `Retry-After: 1`.

The shipped defaults are tenant 16 slots at 10 requests/second with a 40-token
burst, node 8/100/400, administrator 4/20/100, relay 4/10/40 and background
4 slots. PostgreSQL acquisition is capped at 250 ms and statements at 10 s;
node-admission refreshes every 5 seconds and loads at most 10,000 enabled nodes.
Configure these values under `capacity` in the protected control-plane JSON.
Values are bounded at startup so an accidental zero or unbounded value does not
disable admission isolation.

Relay slots are separate from ordinary tenant slots because a relayed stream can
hold a request for the configured 5-minute transport timeout. Operators should
size relay slots for the expected number of simultaneous streams and reserve
capacity for node and administrator work. The current model limits relay work
per control-plane replica; it does not claim a per-tenant stream fairness SLO.

Metrics expose admission rejection/in-flight counts, database pool occupancy and
HTTP duration histograms. Establish production thresholds from concurrent mixed
route and backlog-drain measurements before making an availability or latency
claim.
