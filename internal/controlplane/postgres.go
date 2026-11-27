// Package controlplane uses a PostgreSQL repository boundary. The initial
// adapter executes the operator-installed psql client with fixed SQL and escaped
// psql variables, avoiding a vendored unreviewed database driver. It requires a
// protected PGSERVICE/PGPASSFILE; credentials never appear in process arguments.
package controlplane

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"example.org/agent-runtime/internal/security"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type Postgres struct{ Service string }

func (p Postgres) Query(ctx context.Context, sql string, vars map[string]string) (json.RawMessage, error) {
	if !security.ID(p.Service) {
		return nil, errors.New("invalid PostgreSQL service name")
	}
	args := []string{"--no-psqlrc", "--no-password", "--quiet", "--tuples-only", "--no-align", "--set", "ON_ERROR_STOP=1", "service=" + p.Service}
	for k, v := range vars {
		if !security.ID(k) || strings.ContainsRune(v, 0) {
			return nil, errors.New("invalid SQL variable")
		}
		args = append(args, "--set", k+"="+v)
	}
	cmd := exec.CommandContext(ctx, "psql", args...)
	cmd.Stdin = strings.NewReader(sql)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if e := cmd.Run(); e != nil {
		return nil, errors.New("PostgreSQL operation failed; inspect protected database logs")
	}
	data := bytes.TrimSpace(out.Bytes())
	if len(data) == 0 {
		return json.RawMessage(`null`), nil
	}
	if !json.Valid(data) {
		return nil, errors.New("invalid database JSON result")
	}
	return append(json.RawMessage{}, data...), nil
}

type Node struct {
	ID               string    `json:"id"`
	Endpoint         string    `json:"endpoint"`
	TotalCPU         int       `json:"total_cpu"`
	TotalMemoryMB    int64     `json:"total_memory_mb"`
	ReservedCPU      int       `json:"reserved_cpu"`
	ReservedMemoryMB int64     `json:"reserved_memory_mb"`
	LastHeartbeat    time.Time `json:"last_heartbeat"`
}

func (p Postgres) Nodes(ctx context.Context) (json.RawMessage, error) {
	return p.Query(ctx, `SELECT COALESCE(json_agg(row_to_json(n)),'[]'::json) FROM (SELECT id,endpoint,total_cpu,total_memory_mb,reserved_cpu,reserved_memory_mb,last_heartbeat FROM nodes WHERE enabled ORDER BY id) n;`, nil)
}
func (p Postgres) Authenticate(ctx context.Context, digest string) (string, error) {
	data, e := p.Query(ctx, `SELECT COALESCE(to_json((SELECT organization_id FROM api_keys WHERE sha256=:'digest' AND revoked_at IS NULL AND expires_at>now())),'null'::json);`, map[string]string{"digest": digest})
	if e != nil {
		return "", e
	}
	var tenant string
	if e = json.Unmarshal(data, &tenant); e != nil || tenant == "" {
		return "", errors.New("unauthorized")
	}
	return tenant, nil
}
func (p Postgres) Machines(ctx context.Context, tenant string) (json.RawMessage, error) {
	return p.Query(ctx, `SELECT COALESCE(json_agg(row_to_json(m)),'[]'::json) FROM (SELECT id,node_id,state,generation,resources,metadata,created_at,updated_at FROM machines WHERE organization_id=:'tenant' ORDER BY created_at) m;`, map[string]string{"tenant": tenant})
}
func (p Postgres) Heartbeat(ctx context.Context, id string) (json.RawMessage, error) {
	return p.Query(ctx, `WITH updated AS (UPDATE nodes SET last_heartbeat=now() WHERE id=:'id' AND enabled RETURNING id) SELECT COALESCE(json_agg(updated),'[]'::json) FROM updated;`, map[string]string{"id": id})
}
func (p Postgres) CreateOrganization(ctx context.Context, id, name string) (json.RawMessage, error) {
	if !security.ID(id) || len(name) < 1 || len(name) > 256 {
		return nil, errors.New("invalid organization")
	}
	return p.Query(ctx, `WITH inserted AS (INSERT INTO organizations(id,name) VALUES(:'id',:'name') RETURNING id,name) SELECT row_to_json(inserted) FROM inserted;`, map[string]string{"id": id, "name": name})
}

// Reserve performs quota and capacity accounting in one serializable transaction.
// The account row serializes placements for the same tenant; SKIP LOCKED avoids
// allocating the same node capacity concurrently. Actual remote provisioning is
// a separate durable operation/reconciliation step, not part of this SQL claim.
func (p Postgres) Reserve(ctx context.Context, tenant, id, key, digest, resources string, cpu, memory int) (json.RawMessage, error) {
	if !security.ID(tenant) || !security.ID(id) || cpu < 1 || memory < 128 || len(key) < 1 || len(key) > 128 {
		return nil, errors.New("invalid reservation")
	}
	return p.Query(ctx, `BEGIN ISOLATION LEVEL SERIALIZABLE;
SELECT organization_id AS locked_tenant FROM quotas WHERE organization_id=:'tenant' FOR UPDATE \gset
WITH usage AS (SELECT count(*) AS machines,COALESCE(sum((resources->>'cpu')::int),0) AS cpu,COALESCE(sum((resources->>'memory_mb')::bigint),0) AS memory FROM machines WHERE organization_id=:'tenant' AND state<>'DESTROYED'), candidate AS (SELECT n.id FROM nodes n, quotas q, usage u WHERE q.organization_id=:'tenant' AND n.enabled AND n.last_heartbeat>now()-interval '30 seconds' AND n.total_cpu-n.reserved_cpu>=:'cpu'::int AND n.total_memory_mb-n.reserved_memory_mb>=:'memory'::bigint AND u.machines<q.max_machines AND u.cpu+:'cpu'::int<=q.max_cpu AND u.memory+:'memory'::bigint<=q.max_memory_mb ORDER BY n.reserved_cpu,n.id FOR UPDATE OF n SKIP LOCKED LIMIT 1), reserved AS (UPDATE nodes SET reserved_cpu=reserved_cpu+:'cpu'::int,reserved_memory_mb=reserved_memory_mb+:'memory'::bigint WHERE id=(SELECT id FROM candidate) RETURNING id), inserted AS (INSERT INTO machines(id,organization_id,node_id,state,resources,idempotency_key,request_digest) SELECT :'id',:'tenant',id,'CREATING',:'resources'::jsonb,:'key',:'digest' FROM reserved RETURNING *) SELECT COALESCE((SELECT row_to_json(inserted) FROM inserted),'null'::json);
COMMIT;`, map[string]string{"tenant": tenant, "id": id, "key": key, "digest": digest, "resources": resources, "cpu": fmt.Sprint(cpu), "memory": fmt.Sprint(memory)})
}
