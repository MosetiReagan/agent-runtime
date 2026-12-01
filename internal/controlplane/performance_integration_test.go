//go:build integration

package controlplane

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MosetiReagan/runstead/internal/observability"
	"github.com/MosetiReagan/runstead/pkg/api"
)

type performanceSample struct {
	Phase        string  `json:"phase"`
	Route        string  `json:"route"`
	Tenant       int     `json:"tenant"`
	Status       int     `json:"status"`
	Milliseconds float64 `json:"milliseconds"`
}

type queueSample struct {
	Seconds       float64 `json:"seconds"`
	Depth         int     `json:"depth"`
	OldestSeconds float64 `json:"oldest_seconds"`
}

// TestControlPlanePerformance is deliberately opt-in. It measures the actual
// HTTP/admission/SQL handlers against a disposable PostgreSQL cluster, with
// controlled TLS relay and node-completion fixtures, not executing microVMs.
func TestControlPlanePerformance(t *testing.T) {
	output := os.Getenv("RUNSTEAD_CAPACITY_OUTPUT")
	if output == "" {
		t.Skip("use scripts/benchmark_control_plane.py for an isolated measured run")
	}
	service := os.Getenv("RUNTIME_TEST_PG_SERVICE")
	if service == "" {
		t.Fatal("private PostgreSQL fixture required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	budget, _ := strconv.ParseFloat(os.Getenv("RUNSTEAD_CAPACITY_P95_MS"), 64)
	capacity := DefaultCapacityConfig()
	capacity.PoolAcquireTimeoutMS = 1000
	capacity.TenantSlots = 100
	capacity.TenantRPS = 10000
	capacity.TenantBurst = 10000
	capacity.NodeSlots = 16
	capacity.NodeRPS = 10000
	capacity.NodeBurst = 10000
	capacity.AdminRPS = 10000
	capacity.AdminBurst = 10000
	capacity.RelayRPS = 10000
	capacity.RelayBurst = 10000
	db, err := OpenPostgresWithCapacity(ctx, service, &capacity)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key := func() string {
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(b[:])
	}
	digest := func(key string) string { d := sha256.Sum256([]byte(key)); return hex.EncodeToString(d[:]) }
	admin := key()
	tokens := make([]string, 5)
	nodeTokens := make([]string, 5)
	_, signing, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer upstream.Close()
	relay := NewRelay(signing)
	relay.transport.TLSClientConfig = upstream.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	defer relay.Close()
	handler := &Server{DB: db, AdminDigest: digest(admin), Capacity: capacity, Relay: relay, Metrics: observability.New()}
	handler.Admission, err = NewAdmissionWithCapacity(nil, &capacity)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Metrics.Observe(handler))
	defer server.Close()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.MaxIdleConns = 200
	transport.MaxIdleConnsPerHost = 150
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second}
	defer client.CloseIdleConnections()
	var mu sync.Mutex
	var samples []performanceSample
	var failures []string
	call := func(phase, route, method, path, token, idempotency string, tenant int, payload any) (int, []byte) {
		body, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, bytes.NewReader(body))
		if err != nil {
			panic(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		if idempotency != "" {
			req.Header.Set("Idempotency-Key", idempotency)
		}
		began := time.Now()
		res, err := client.Do(req)
		status := 0
		var data []byte
		if err == nil {
			status = res.StatusCode
			data, err = io.ReadAll(io.LimitReader(res.Body, 1<<20))
			res.Body.Close()
		}
		if phase != "" {
			mu.Lock()
			samples = append(samples, performanceSample{phase, route, tenant, status, float64(time.Since(began)) / float64(time.Millisecond)})
			if err != nil {
				failures = append(failures, phase+":"+route+":transport")
			}
			mu.Unlock()
		}
		return status, data
	}
	must := func(method, path, token, idempotency string, payload any, want int) []byte {
		t.Helper()
		status, data := call("", "", method, path, token, idempotency, -1, payload)
		if status != want {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, status, want, data)
		}
		return data
	}
	for i := range tokens {
		tokens[i] = key()
		nodeTokens[i] = key()
		org := fmt.Sprintf("perf-tenant-%d", i)
		node := fmt.Sprintf("perf-node-%d", i)
		must("POST", "/admin/organizations", admin, "", map[string]any{"id": org, "name": org}, 201)
		must("PUT", "/admin/organizations/"+org+"/quota", admin, "", map[string]int{"max_cpu": 1000, "max_memory_mb": 256000, "max_machines": 1000, "max_disk_gb": 1000}, 200)
		must("POST", "/admin/organizations/"+org+"/keys", admin, "", map[string]any{"id": org + "-key", "sha256": digest(tokens[i]), "expires_at": time.Now().Add(time.Hour)}, 201)
		must("POST", "/admin/nodes", admin, "", map[string]any{"id": node, "sha256": digest(nodeTokens[i]), "total_cpu": 1000, "total_memory_mb": 256000, "total_disk_gb": 1000, "endpoint": upstream.URL}, 201)
		must("POST", "/internal/v1/nodes/"+node+"/heartbeat", nodeTokens[i], "", nil, 204)
	}
	handler.StartAdmission(ctx)
	spec := api.CreateRequest{Template: "default", Persistence: true, Resources: api.Resources{CPU: 1, MemoryMB: 256, DiskGB: 1}}
	var target struct {
		ID   string `json:"id"`
		Node string `json:"node_id"`
	}
	if err := json.Unmarshal(must("POST", "/v1/machines", tokens[0], "relay-target", spec, 202), &target); err != nil {
		t.Fatal(err)
	}
	nodeIndex := 0
	fmt.Sscanf(target.Node, "perf-node-%d", &nodeIndex)
	var initial Job
	json.Unmarshal(must("POST", "/internal/v1/nodes/"+target.Node+"/jobs/claim", nodeTokens[nodeIndex], "", nil, 200), &initial)
	must("POST", "/internal/v1/nodes/"+target.Node+"/jobs/"+initial.ID+"/complete", nodeTokens[nodeIndex], "", JobResult{Lease: initial.Lease, State: api.Running, Generation: 1}, 204)
	// Hold real proxied streams in every relay slot while normal traffic runs.
	streamCtx, stopStreams := context.WithCancel(ctx)
	var streams []*http.Response
	defer func() {
		stopStreams()
		for _, r := range streams {
			r.Body.Close()
		}
	}()
	streamPath := "/v1/machines/" + target.ID + "/executions/perf/stream"
	for i := 0; i < capacity.RelaySlots; i++ {
		req, _ := http.NewRequestWithContext(streamCtx, "GET", server.URL+streamPath, nil)
		req.Header.Set("Authorization", "Bearer "+tokens[0])
		res, err := (&http.Client{Transport: transport}).Do(req)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("held relay %d: %v", i, err)
		}
		streams = append(streams, res)
	}
	must("GET", streamPath, tokens[0], "", nil, 503)
	must("GET", "/v1/machines/"+target.ID, tokens[1], "", nil, 404)
	paths := []string{"/v1/machines", "/v1/organization", "/v1/organization/members", "/v1/usage"}
	for _, path := range paths {
		must("GET", path, tokens[0], "", nil, 200)
	}
	var peak atomic.Int64
	mixed := func(phase string) {
		var wg sync.WaitGroup
		start := make(chan struct{})
		var active atomic.Int64
		for worker := 0; worker < 100; worker++ {
			wg.Add(1)
			go func(worker int) {
				defer wg.Done()
				<-start
				for j := 0; j < 10; j++ {
					current := active.Add(1)
					for old := peak.Load(); current > old && !peak.CompareAndSwap(old, current); old = peak.Load() {
					}
					index := (worker + j) % len(paths)
					status, _ := call(phase, paths[index], "GET", paths[index], tokens[worker%5], "", worker%5, nil)
					active.Add(-1)
					if status != 200 {
						mu.Lock()
						failures = append(failures, fmt.Sprintf("%s:http-%d", phase, status))
						mu.Unlock()
					}
				}
			}(worker)
		}
		close(start)
		wg.Wait()
	}
	mixed("cold_with_saturated_relay")
	mixed("mixed_with_saturated_relay")
	// Queue create intents with no node workers, then measure dispatch drain.
	for i := 0; i < 100; i++ {
		status, _ := call("enqueue", "create", "POST", "/v1/machines", tokens[i%5], fmt.Sprintf("backlog-%d", i), i%5, spec)
		if status != 202 {
			t.Fatalf("enqueue %d returned %d", i, status)
		}
	}
	queue := func() (queueSample, error) {
		raw, err := db.Query(ctx, `SELECT jsonb_build_object('depth',count(*),'oldest_seconds',COALESCE(extract(epoch FROM clock_timestamp()-min(created_at)),0)) FROM hosted_jobs WHERE state IN ('QUEUED','LEASED');`, nil)
		var q queueSample
		if err == nil {
			err = json.Unmarshal(raw, &q)
		}
		return q, err
	}
	first, err := queue()
	if err != nil || first.Depth != 100 {
		t.Fatalf("initial queue %+v: %v", first, err)
	}
	began := time.Now()
	var queueRows []queueSample
	queueRows = append(queueRows, first)
	stopMonitor := make(chan struct{})
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopMonitor:
				return
			case <-ticker.C:
				q, err := queue()
				if err == nil {
					q.Seconds = time.Since(began).Seconds()
					queueRows = append(queueRows, q)
				}
			}
		}
	}()
	var drain sync.WaitGroup
	var completed atomic.Int64
	for i := 0; i < 5; i++ {
		drain.Add(1)
		go func(i int) {
			defer drain.Done()
			base := fmt.Sprintf("/internal/v1/nodes/perf-node-%d", i)
			for ctx.Err() == nil {
				status, data := call("drain", "claim", "POST", base+"/jobs/claim", nodeTokens[i], "", -1, nil)
				if status == 204 {
					return
				}
				var job Job
				if status != 200 || json.Unmarshal(data, &job) != nil {
					mu.Lock()
					failures = append(failures, "drain:claim")
					mu.Unlock()
					return
				}
				if job.ID == "" {
					return
				}
				status, _ = call("drain", "complete", "POST", base+"/jobs/"+job.ID+"/complete", nodeTokens[i], "", -1, JobResult{Lease: job.Lease, State: api.Running, Generation: 1})
				if status != 204 {
					mu.Lock()
					failures = append(failures, fmt.Sprintf("drain:complete-%d", status))
					mu.Unlock()
					return
				}
				completed.Add(1)
			}
		}(i)
	}
	mixed("mixed_during_backlog_drain")
	drain.Wait()
	close(stopMonitor)
	<-monitorDone
	drainSeconds := time.Since(began).Seconds()
	last, err := queue()
	if err != nil || last.Depth != 0 || completed.Load() != 100 {
		t.Fatalf("queue not drained: %+v completed=%d err=%v", last, completed.Load(), err)
	}
	last.Seconds = drainSeconds
	queueRows = append(queueRows, last)
	stopStreams()
	for _, r := range streams {
		r.Body.Close()
	}
	streams = nil
	// A cancelled held stream must release every relay slot.
	deadline := time.Now().Add(3 * time.Second)
	for len(handler.Admission.lanes[relayTraffic].slots) > 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(handler.Admission.lanes[relayTraffic].slots) != 0 {
		t.Fatal("relay slots leaked")
	}
	metrics := must("GET", "/metrics", admin, "", nil, 200)
	if !bytes.Contains(metrics, []byte("agent_runtime_http_duration_seconds_bucket")) {
		t.Fatal("histogram missing")
	}

	// Exercise the real billing claim/send/ack loop with a controlled TLS receiver.
	billingKey := []byte(strings.Repeat("b", 32))
	seen := map[string]bool{}
	var billingMu sync.Mutex
	var badSignature atomic.Bool
	receiver := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		id := r.Header.Get("Idempotency-Key")
		mac := hmac.New(sha256.New, billingKey)
		mac.Write([]byte(id + "\n"))
		mac.Write(data)
		if r.Header.Get("X-Runtime-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) || id == "" {
			badSignature.Store(true)
			w.WriteHeader(401)
			return
		}
		billingMu.Lock()
		seen[id] = true
		billingMu.Unlock()
		w.WriteHeader(204)
	}))
	defer receiver.Close()
	raw, err := db.Query(ctx, `WITH added AS (
 INSERT INTO usage_records(organization_id,machine_id,period_start,period_end,cpu_milliseconds,memory_mb_milliseconds)
 SELECT organization_id,id,clock_timestamp()-interval '1 second',clock_timestamp(),1000,256000 FROM machines ORDER BY id LIMIT 100
 RETURNING id,organization_id
 ), events AS (
 INSERT INTO billing_outbox(organization_id,usage_record_id,payload)
 SELECT organization_id,id,jsonb_build_object('usage_record_id',id,'fixture',true) FROM added RETURNING id
 ) SELECT to_json(count(*)) FROM events;`, nil)
	if err != nil || string(raw) != "100" {
		t.Fatalf("billing seed %s: %v", raw, err)
	}
	billingURL, _ := url.Parse(receiver.URL + "/v1/runtime-usage")
	billing := &Billing{DB: db, endpoint: billingURL, key: billingKey, source: "capacity-fixture", client: receiver.Client()}
	billingCtx, stopBilling := context.WithCancel(ctx)
	billingDone := make(chan struct{})
	billingBegan := time.Now()
	go func() { defer close(billingDone); billing.Run(billingCtx) }()
	var billingQueue []queueSample
	loadDone := make(chan struct{})
	go func() { defer close(loadDone); mixed("mixed_during_billing_drain") }()
	for {
		raw, err = db.Query(ctx, `SELECT jsonb_build_object('depth',count(*),'oldest_seconds',COALESCE(extract(epoch FROM clock_timestamp()-min(available_at)),0)) FROM billing_outbox WHERE delivered_at IS NULL;`, nil)
		var q queueSample
		if err != nil || json.Unmarshal(raw, &q) != nil {
			stopBilling()
			<-billingDone
			t.Fatalf("billing queue: %v", err)
		}
		q.Seconds = time.Since(billingBegan).Seconds()
		billingQueue = append(billingQueue, q)
		if q.Depth == 0 {
			break
		}
		if time.Since(billingBegan) > 15*time.Second {
			failures = append(failures, "billing:drain-budget")
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	stopBilling()
	<-billingDone
	<-loadDone
	billingMu.Lock()
	billingDelivered := len(seen)
	billingMu.Unlock()
	if billingDelivered != 100 || badSignature.Load() {
		failures = append(failures, "billing:signature-or-delivery-count")
	}
	billingSeconds := time.Since(billingBegan).Seconds()
	// Measure the bounded fleet refresh at its documented 10,000-node limit.
	_, err = db.Query(ctx, `WITH added AS (
 INSERT INTO nodes(id,endpoint,token_reference,total_cpu,total_memory_mb,enabled,token_sha256,total_disk_gb)
 SELECT 'perf-scale-'||n,'','sha256',1,128,true,lpad(n::text,64,'0'),1 FROM generate_series(1,9995) n RETURNING id
 ) SELECT to_json(count(*)) FROM added;`, nil)
	if err != nil {
		t.Fatal(err)
	}
	var refreshMS []float64
	for i := 0; i < 10; i++ {
		mark := time.Now()
		if err := handler.refreshNodeAdmission(ctx); err != nil {
			t.Fatal(err)
		}
		refreshMS = append(refreshMS, float64(time.Since(mark))/float64(time.Millisecond))
	}
	sort.Float64s(refreshMS)
	if budget > 0 && refreshMS[len(refreshMS)-1] > 1000 {
		failures = append(failures, "node-refresh:local-one-second-budget")
	}
	_, err = db.Query(ctx, `WITH added AS (INSERT INTO nodes(id,endpoint,token_reference,total_cpu,total_memory_mb,enabled,token_sha256,total_disk_gb) VALUES('perf-overflow','','sha256',1,128,true,repeat('f',64),1) RETURNING id) SELECT to_json(count(*)) FROM added;`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if handler.refreshNodeAdmission(ctx) == nil {
		t.Fatal("10,001-node refresh was not rejected")
	}
	grouped := map[string][]float64{}
	for _, r := range samples {
		grouped[r.Phase] = append(grouped[r.Phase], r.Milliseconds)
		grouped[fmt.Sprintf("%s/tenant-%d", r.Phase, r.Tenant)] = append(grouped[fmt.Sprintf("%s/tenant-%d", r.Phase, r.Tenant)], r.Milliseconds)
	}
	summary := map[string]map[string]any{}
	for phase, values := range grouped {
		sort.Float64s(values)
		percent := func(q float64) float64 { return values[int(math.Ceil(q*float64(len(values))))-1] }
		summary[phase] = map[string]any{"count": len(values), "p50_ms": percent(.50), "p95_ms": percent(.95), "p99_ms": percent(.99)}
	}
	for _, phase := range []string{"mixed_with_saturated_relay", "mixed_during_backlog_drain", "mixed_during_billing_drain"} {
		if budget > 0 && summary[phase]["p95_ms"].(float64) > budget {
			failures = append(failures, phase+":p95-exceeds-local-reference-budget")
		}
		for tenant := 0; tenant < 5; tenant++ {
			name := fmt.Sprintf("%s/tenant-%d", phase, tenant)
			if budget > 0 && summary[name]["p95_ms"].(float64) > budget {
				failures = append(failures, name+":p95-exceeds-local-reference-budget")
			}
		}
	}
	status := "PASSED"
	if len(failures) > 0 {
		status = "FAILED"
	}
	executable, _ := os.Executable()
	binary, err := os.Open(executable)
	if err != nil {
		t.Fatal(err)
	}
	binaryHash := sha256.New()
	_, err = io.Copy(binaryHash, binary)
	binary.Close()
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]any{"schema_version": 1, "benchmark_executable_sha256": hex.EncodeToString(binaryHash.Sum(nil)), "status": status, "observed_at": time.Now().UTC().Format(time.RFC3339), "source_commit": os.Getenv("RUNSTEAD_CAPACITY_SOURCE"), "go_toolchain": runtime.Version(), "logical_cpus": runtime.NumCPU(), "scope": "real HTTP/admission/SQL on isolated PostgreSQL; controlled TLS relay and node-result fixtures; no VM boot or production SLO", "capacity": capacity, "configuration": map[string]any{"concurrency": 100, "tenants": 5, "requests_per_phase": 1000, "cache_policy": "cold phase retained separately; reference budget applies to warmed mixed phases", "backlog_jobs": 100, "held_relay_streams": capacity.RelaySlots, "local_reference_p95_ms": budget, "thresholds_enforced": budget > 0}, "peak_requests": peak.Load(), "summary": summary, "queue_samples": queueRows, "drain_seconds": drainSeconds, "completed_jobs": completed.Load(), "billing_queue_samples": billingQueue, "billing_delivered": billingDelivered, "billing_drain_seconds": billingSeconds, "node_refresh_10000_ms": refreshMS, "node_refresh_10001_rejected": true, "measurements": samples, "errors": failures, "cleanup": map[string]any{"relay_slots": len(handler.Admission.lanes[relayTraffic].slots), "queued_jobs": last.Depth, "postgres": "stopped and temporary cluster removed by runner"}}
	data, _ := json.MarshalIndent(result, "", "  ")
	file, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.Write(append(data, '\n'))
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(output), "control-plane-metrics.txt"), metrics, 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("mixed p95 %.3f ms; with backlog %.3f ms; drain %.3f s", summary["mixed_with_saturated_relay"]["p95_ms"], summary["mixed_during_backlog_drain"]["p95_ms"], drainSeconds)
	if len(failures) > 0 {
		t.Fatalf("capacity checks failed: %s", strings.Join(failures, ","))
	}
}
