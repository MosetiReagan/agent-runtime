//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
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
	db := controlplane.Postgres{Service: service}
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
	if err := local.Save(m); err != nil {
		t.Fatal(err)
	}
	metadata, err := machine.OpenPostgres(local, db.Query, "fixture-node", true)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := metadata.Get(m.ID, m.Tenant); err != nil || got.ID != m.ID {
		t.Fatalf("imported machine: %+v, %v", got, err)
	}
	m.Generation++
	if err := metadata.Save(m); err != nil {
		t.Fatal(err)
	}
	if items, err := metadata.ListPage(m.Tenant, "", 2); err != nil || len(items) != 1 || items[0].Generation != 2 {
		t.Fatalf("PostgreSQL runtime metadata page: %+v, %v", items, err)
	}
}
