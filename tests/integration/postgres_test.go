//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MosetiReagan/runstead/internal/controlplane"
	"github.com/MosetiReagan/runstead/internal/machine"
	"github.com/MosetiReagan/runstead/pkg/api"
)

func TestHostedDatabase(t *testing.T) {
	service := os.Getenv("RUNTIME_TEST_PG_SERVICE")
	if service == "" {
		t.Fatal("run with scripts/verify_database.py to create an isolated PostgreSQL instance")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	db, err := controlplane.OpenPostgres(ctx, service)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	custom, err := controlplane.OpenPostgresWithCapacity(ctx, service, &controlplane.CapacityConfig{QueryTimeoutMS: 23000})
	if err != nil {
		t.Fatal(err)
	}
	rawTimeout, err := custom.Query(ctx, `SELECT to_json(current_setting('statement_timeout'));`, nil)
	custom.Close()
	if err != nil || string(rawTimeout) != `"23s"` {
		t.Fatalf("configured SQL timeout was not applied: %s %v", rawTimeout, err)
	}
	admin := strings.Repeat("A", 40)
	memberKey := strings.Repeat("M", 40)
	handler := controlplane.Server{DB: db, AdminDigest: keyDigest(admin)}
	request := func(method, path, token, key string, payload any, want int) []byte {
		t.Helper()
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(data)).WithContext(ctx)
		r.Header.Set("Authorization", "Bearer "+token)
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("X-Request-ID") == "" {
			t.Fatalf("%s %s: want %d, got %d %s", method, path, want, w.Code, w.Body.Bytes())
		}
		return w.Body.Bytes()
	}
	call := func(method, path, token string, payload any, want int) []byte {
		t.Helper()
		return request(method, path, token, "", payload, want)
	}
	hour := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	call("GET", "/v1/readiness", admin, nil, 200)
	for _, org := range []struct{ name, token string }{{"tenant-one", fixtureKey}, {"tenant-two", otherKey}} {
		call("POST", "/admin/organizations", admin, map[string]any{"id": org.name, "name": org.name}, 201)
		call("PUT", "/admin/organizations/"+org.name+"/quota", admin,
			map[string]int{"max_cpu": 2, "max_memory_mb": 512, "max_machines": 2, "max_disk_gb": 2}, 200)
		call("POST", "/admin/organizations/"+org.name+"/keys", admin,
			map[string]any{"id": org.name + "-key", "sha256": keyDigest(org.token), "expires_at": hour}, 201)
	}
	if value := call("GET", "/v1/organization", fixtureKey, nil, 200); !bytes.Contains(value, []byte(`"owner"`)) {
		t.Fatalf("organization role missing: %s", value)
	}
	call("POST", "/admin/users", admin, map[string]string{"id": "member", "subject": "local-fixture-user"}, 201)
	call("PUT", "/v1/organization/members/member", fixtureKey, map[string]string{"role": "member"}, 200)
	call("POST", "/v1/organization/keys", fixtureKey, map[string]any{"id": "member-key", "user_id": "member",
		"sha256": keyDigest(memberKey), "expires_at": hour}, 201)
	call("GET", "/v1/organization/members", memberKey, nil, 403)
	call("GET", "/v1/version", memberKey, nil, 200)
	nodeTokens := map[string]string{"node-one": strings.Repeat("X", 40), "node-two": strings.Repeat("Y", 40)}
	for node, token := range nodeTokens {
		call("POST", "/admin/nodes", admin, map[string]any{"id": node, "sha256": keyDigest(token),
			"total_cpu": 1, "total_memory_mb": 256, "total_disk_gb": 1}, 201)
		call("POST", "/internal/v1/nodes/"+node+"/heartbeat", otherKey, nil, 401)
		call("POST", "/internal/v1/nodes/"+node+"/heartbeat", token, nil, 204)
	}
	spec := api.CreateRequest{Template: "default", Persistence: true, Resources: api.Resources{CPU: 1, MemoryMB: 256, DiskGB: 1}}
	type record struct {
		ID   string `json:"id"`
		Node string `json:"node_id"`
	}
	var first, second, replay record
	decode := func(body []byte, value any) {
		t.Helper()
		if err := json.Unmarshal(body, value); err != nil {
			t.Fatalf("%v decoding %s", err, body)
		}
	}
	decode(request("POST", "/v1/machines", fixtureKey, "first", spec, 202), &first)
	decode(request("POST", "/v1/machines", fixtureKey, "first", spec, 200), &replay)
	decode(request("POST", "/v1/machines", fixtureKey, "second", spec, 202), &second)
	if replay != first || first.Node == second.Node || first.ID == "" || second.ID == "" {
		t.Fatalf("placement/replay first=%+v second=%+v replay=%+v", first, second, replay)
	}
	request("POST", "/v1/machines", fixtureKey, "third", spec, 409)
	call("GET", "/v1/machines/"+first.ID, otherKey, nil, 404)
	call("GET", "/v1/machines?limit=0", fixtureKey, nil, 400)
	call("PUT", "/v1/machines/"+first.ID+"/exec", fixtureKey, nil, 405)
	var page struct {
		Machines []record
		Cursor   string `json:"next_cursor"`
	}
	decode(call("GET", "/v1/machines?limit=1", fixtureKey, nil, 200), &page)
	if len(page.Machines) != 1 || page.Cursor != page.Machines[0].ID {
		t.Fatalf("first page: %+v", page)
	}
	decode(call("GET", "/v1/machines?limit=1&after="+page.Cursor, fixtureKey, nil, 200), &page)
	if len(page.Machines) != 1 || page.Cursor != "" {
		t.Fatalf("last page: %+v", page)
	}
	if body := call("GET", "/v1/nodes", otherKey, nil, 200); !bytes.Contains(body, []byte(`"nodes": []`)) && !bytes.Contains(body, []byte(`"nodes":[]`)) {
		t.Fatalf("foreign node inventory = %s", body)
	}
	for _, allocated := range []record{first, second} {
		path := "/internal/v1/nodes/" + allocated.Node
		token := nodeTokens[allocated.Node]
		var job controlplane.Job
		decode(call("POST", path+"/jobs/claim", token, nil, 200), &job)
		if job.MachineID != allocated.ID || job.Action != "create" || job.Tenant != "tenant-one" {
			t.Fatalf("incorrect lease: %+v", job)
		}
		result := controlplane.JobResult{Lease: "wrong", State: api.Running, Generation: 3}
		call("POST", path+"/jobs/"+job.ID+"/complete", token, result, 409)
		result.Lease = job.Lease
		call("POST", path+"/jobs/"+job.ID+"/complete", token, result, 204)
		observation := []controlplane.Observation{{MachineID: allocated.ID, Generation: 3, State: api.Running, RuntimeMilliseconds: 1000}}
		for i := 0; i < 2; i++ {
			call("POST", path+"/observations", token, observation, 204)
		}
	}
	var results struct {
		CPU    int
		Outbox int
		Events int
	}
	body, err := db.Query(ctx, `SELECT json_build_object('cpu',(SELECT sum(cpu_milliseconds) FROM usage_records),
 'outbox',(SELECT count(*) FROM billing_outbox),'events',(SELECT count(*) FROM audit_events));`, nil)
	if err != nil {
		t.Fatal(err)
	}
	decode(body, &results)
	if results.CPU != 2000 || results.Outbox != 2 || results.Events < 10 {
		t.Fatalf("accounting and audit totals = %+v", results)
	}
	target := "node-three"
	targetKey := strings.Repeat("Z", 40)
	call("POST", "/admin/nodes", admin, map[string]any{"id": target, "sha256": keyDigest(targetKey),
		"total_cpu": 1, "total_memory_mb": 256, "total_disk_gb": 1}, 201)
	path := "/internal/v1/nodes/" + target
	call("POST", path+"/heartbeat", targetKey, nil, 204)
	recoveryPath := "/admin/machines/" + first.ID + "/recover"
	recovery := map[string]any{"source_node": first.Node, "target_node": target, "backup_id": "fixture-backup",
		"source_fenced": false, "fencing_reference": "fixture-fencing-record"}
	request("POST", recoveryPath, admin, "recovery", recovery, 400)
	recovery["source_fenced"] = true
	request("POST", recoveryPath, admin, "recovery", recovery, 409)
	call("DELETE", "/admin/nodes/"+first.Node, admin, nil, 200)
	var moved record
	decode(request("POST", recoveryPath, admin, "recovery", recovery, 202), &moved)
	if moved.ID != first.ID || moved.Node != target {
		t.Fatalf("recovery moved the wrong allocation: %+v", moved)
	}
	request("POST", recoveryPath, admin, "recovery", recovery, 200)
	var recoveryJob controlplane.Job
	decode(call("POST", path+"/jobs/claim", targetKey, nil, 200), &recoveryJob)
	if recoveryJob.Action != "recover" || recoveryJob.MachineID != first.ID || recoveryJob.BackupID != "fixture-backup" {
		t.Fatalf("incorrect recovery job: %+v", recoveryJob)
	}
	call("POST", path+"/jobs/"+recoveryJob.ID+"/complete", targetKey,
		controlplane.JobResult{Lease: recoveryJob.Lease, State: api.Running, Generation: 4}, 204)
	var allocation map[string]int
	body, err = db.Query(ctx, `SELECT jsonb_object_agg(id,reserved_disk_gb) FROM nodes;`, nil)
	if err != nil {
		t.Fatal(err)
	}
	decode(body, &allocation)
	if allocation[first.Node] != 0 || allocation[second.Node] != 1 || allocation[target] != 1 {
		t.Fatalf("disk reservations after recovery = %+v", allocation)
	}
	call("DELETE", "/v1/organization/members/member", fixtureKey, nil, 200)
	call("GET", "/v1/organization", memberKey, nil, 401)

	local, err := machine.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	m := api.Machine{ID: "test-machine", Tenant: "tenant-one", Generation: 1, State: api.Stopped}
	if err := local.Save(ctx, m); err != nil {
		t.Fatal(err)
	}
	metadata, err := machine.OpenPostgres(ctx, local, db.Query, "fixture-node", true)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := metadata.Get(ctx, m.ID, m.Tenant); err != nil || got.ID != m.ID {
		t.Fatalf("imported machine: %+v, %v", got, err)
	}
	m.Generation++
	if err := metadata.Save(ctx, m); err != nil {
		t.Fatal(err)
	}
	if items, err := metadata.ListPage(ctx, m.Tenant, "", 2); err != nil || len(items) != 1 || items[0].Generation != 2 {
		t.Fatalf("PostgreSQL runtime metadata page: %+v, %v", items, err)
	}
	cancelled, cancelQuery := context.WithCancel(ctx)
	cancelQuery()
	if _, err := metadata.Get(cancelled, m.ID, m.Tenant); !errors.Is(err, context.Canceled) {
		t.Fatalf("metadata ignored request cancellation: %v", err)
	}
	value := "'; SELECT pg_sleep(10); --"
	if raw, err := db.Query(ctx, `SELECT to_json(@value::text);`, map[string]string{"value": value}); err != nil || string(raw) != `"'; SELECT pg_sleep(10); --"` {
		t.Fatalf("parameterized SQL changed value: %s %v", raw, err)
	}
	short, cancelQuery := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancelQuery()
	if _, err := db.Query(short, `SELECT to_json(pg_sleep(3));`, nil); err == nil {
		t.Fatal("database ignored deadline")
	}
	call("POST", "/admin/organizations", admin, map[string]any{"id": "tenant-one", "name": "duplicate"}, 409)
	request("PATCH", "/v1/machines/"+moved.ID+"/disk", fixtureKey, "grow", map[string]int{"disk_gb": 2}, 409)
	call("PUT", "/admin/organizations/tenant-one/quota", admin,
		map[string]int{"max_cpu": 2, "max_memory_mb": 512, "max_machines": 2, "max_disk_gb": 4}, 200)
	call("POST", "/admin/nodes", admin, map[string]any{"id": target, "sha256": keyDigest(targetKey),
		"total_cpu": 1, "total_memory_mb": 256, "total_disk_gb": 3}, 201)
	call("POST", path+"/heartbeat", targetKey, nil, 204)
	request("PATCH", "/v1/machines/"+moved.ID+"/disk", fixtureKey, "grow", map[string]int{"disk_gb": 3}, 202)
	var resizeJob controlplane.Job
	decode(call("POST", path+"/jobs/claim", targetKey, nil, 200), &resizeJob)
	call("POST", path+"/jobs/"+resizeJob.ID+"/complete", targetKey,
		controlplane.JobResult{Lease: resizeJob.Lease, State: api.Failed, Generation: 5, DiskConfirmedGB: 1, DiskResizePending: true}, 204)
	var resized struct {
		Disk  api.DiskAllocation
		State api.State
	}
	decode(call("GET", "/v1/machines/"+moved.ID, fixtureKey, nil, 200), &resized)
	if resized.Disk.ReservedGB != 3 || resized.Disk.ConfirmedGB == nil || *resized.Disk.ConfirmedGB != 1 || resized.Disk.ResizeState != "RECONCILIATION_REQUIRED" || resized.State != api.Running {
		t.Fatalf("ambiguous resize released capacity or claimed success: %+v", resized)
	}
	call("POST", path+"/observations", targetKey, []controlplane.Observation{{MachineID: moved.ID, Generation: 6, State: api.Running, DiskConfirmedGB: 3}}, 204)
	decode(call("GET", "/v1/machines/"+moved.ID, fixtureKey, nil, 200), &resized)
	if resized.Disk.ResizeState != "IDLE" || resized.Disk.ConfirmedGB == nil || *resized.Disk.ConfirmedGB != 3 {
		t.Fatalf("resize observation did not reconcile: %+v", resized)
	}
	rotatedKey := strings.Repeat("R", 40)
	call("POST", "/admin/nodes/"+target+"/credentials", admin, map[string]string{"previous_sha256": keyDigest(targetKey), "sha256": keyDigest(rotatedKey)}, 200)
	call("POST", path+"/heartbeat", targetKey, nil, 401)
	call("POST", path+"/heartbeat", rotatedKey, nil, 204)
	// A public caller cannot obtain reserved node capacity merely by choosing
	// an internal path. Rejected public requests also leave coordination usable.
	for index := 0; index < 100; index++ {
		for _, route := range []string{"/v1/machines", path + "/heartbeat"} {
			r := httptest.NewRequest("POST", route, nil).WithContext(ctx)
			r.Header.Set("Authorization", "Bearer "+strings.Repeat("Q", 40))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != 401 && w.Code != 429 && w.Code != 503 {
				t.Fatalf("unexpected flood rejection: %d", w.Code)
			}
		}
	}
	call("POST", path+"/heartbeat", rotatedKey, nil, 204)
}

func TestHostedRestoredDatabase(t *testing.T) {
	if os.Getenv("RUNTIME_TEST_RESTORE") != "1" {
		t.Skip("isolated restore drill only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := controlplane.OpenPostgres(ctx, os.Getenv("RUNTIME_TEST_PG_SERVICE"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if !db.Ready(ctx) {
		t.Fatal("restored schema unavailable")
	}
	handler := controlplane.Server{DB: db}
	for _, test := range []struct {
		key  string
		want int
	}{{fixtureKey, 200}, {strings.Repeat("M", 40), 401}} {
		r := httptest.NewRequest("GET", "/v1/version", nil).WithContext(ctx)
		r.Header.Set("Authorization", "Bearer "+test.key)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != test.want {
			t.Fatalf("restored authorization: want %d got %d", test.want, w.Code)
		}
	}
	raw, err := db.Query(ctx, `SELECT to_json((SELECT count(*) FROM billing_outbox)=2 AND
 (SELECT count(*) FROM nodes WHERE NOT enabled)>=1 AND (SELECT count(*) FROM audit_events)>10);`, nil)
	if err != nil || string(raw) != "true" {
		t.Fatalf("restored billing/fencing/audit invariants: %s %v", raw, err)
	}
}
