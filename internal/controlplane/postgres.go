// Package controlplane uses the operator's libpq service and psql client with
// fixed SQL and quoted psql variables. Database credentials stay in libpq.
package controlplane

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
)

var errUnauthorized = errors.New("credentials not authorized")

type Postgres struct{ Service string }

func (p Postgres) Ready(ctx context.Context) bool {
	result, err := p.Query(ctx, `SELECT to_json(EXISTS (SELECT 1 FROM schema_migrations WHERE version=9));`, nil)
	return err == nil && string(result) == "true"
}

const databaseOutputLimit = 16 << 20

var databaseSlots = make(chan struct{}, 32)

type databaseOutput struct{ data bytes.Buffer }

func (w *databaseOutput) Write(data []byte) (int, error) {
	if w.data.Len()+len(data) > databaseOutputLimit {
		return 0, errors.New("PostgreSQL response exceeds limit")
	}
	return w.data.Write(data)
}

func (p Postgres) Query(ctx context.Context, sql string, vars map[string]string) (json.RawMessage, error) {
	if !security.ID(p.Service) {
		return nil, errors.New("invalid PostgreSQL service name")
	}
	args := []string{"--no-psqlrc", "--no-password", "--quiet", "--tuples-only", "--no-align",
		"--set", "ON_ERROR_STOP=1", "service=" + p.Service}
	for k, v := range vars {
		if !security.ID(k) || strings.ContainsRune(v, 0) {
			return nil, errors.New("invalid SQL variable")
		}
		args = append(args, "--set", k+"="+v)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case databaseSlots <- struct{}{}:
		defer func() { <-databaseSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	cmd := exec.CommandContext(ctx, "psql", args...)
	cmd.Stdin = strings.NewReader(sql)
	var out databaseOutput
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, errors.New("PostgreSQL operation failed")
	}
	data := bytes.TrimSpace(out.data.Bytes())
	if len(data) == 0 {
		return json.RawMessage("null"), nil
	}
	if !json.Valid(data) {
		return nil, errors.New("invalid database JSON result")
	}
	return append(json.RawMessage{}, data...), nil
}

func (p Postgres) Nodes(ctx context.Context) (json.RawMessage, error) {
	return p.Query(ctx, `SELECT COALESCE(json_agg(row_to_json(n)),'[]'::json) FROM (
 SELECT id,endpoint,total_cpu,total_memory_mb,total_disk_gb,reserved_cpu,reserved_memory_mb,reserved_disk_gb,enabled,
 CASE WHEN isfinite(last_heartbeat) THEN last_heartbeat END AS last_heartbeat,
 enabled AND last_heartbeat > clock_timestamp() - interval '30 seconds' AS online
 FROM nodes ORDER BY id) n;`, nil)
}

func (p Postgres) Machines(ctx context.Context, tenant, after string, limit int) (json.RawMessage, error) {
	return p.Query(ctx, `WITH page AS (
 SELECT m AS entry,m.id FROM machines m WHERE m.organization_id=:'tenant' AND m.id COLLATE "C">:'after'
 ORDER BY m.id COLLATE "C" LIMIT (:'limit'::int+1)
 ), included AS (
 SELECT entry,id FROM page ORDER BY id COLLATE "C" LIMIT :'limit'::int
 )
 SELECT jsonb_build_object(
 'machines',COALESCE((SELECT jsonb_agg(hosted_machine(entry) ORDER BY id COLLATE "C") FROM included),'[]'::jsonb),
 'next_cursor',CASE WHEN (SELECT count(*) FROM page)>:'limit'::int
 THEN (SELECT id FROM included ORDER BY id COLLATE "C" DESC LIMIT 1) ELSE '' END);`,
		map[string]string{"tenant": tenant, "after": after, "limit": fmt.Sprint(limit)})
}

func (p Postgres) TenantNodes(ctx context.Context, tenant string) (json.RawMessage, error) {
	return p.Query(ctx, `SELECT jsonb_build_object('nodes',COALESCE(jsonb_agg(jsonb_build_object(
 'id',n.id,'online',n.enabled AND n.last_heartbeat>clock_timestamp()-interval '30 seconds') ORDER BY n.id),'[]'::jsonb))
 FROM nodes n WHERE EXISTS(SELECT 1 FROM machines m WHERE m.node_id=n.id AND m.organization_id=:'tenant' AND m.state<>'DESTROYED');`,
		map[string]string{"tenant": tenant})
}

func (p Postgres) Machine(ctx context.Context, tenant, id string) (json.RawMessage, error) {
	return p.Query(ctx, `SELECT hosted_machine(m) FROM machines m WHERE m.organization_id=:'tenant' AND m.id=:'id';`,
		map[string]string{"tenant": tenant, "id": id})
}

type organization struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (p Postgres) CreateOrganization(ctx context.Context, req organization) (json.RawMessage, error) {
	return p.Query(ctx, `WITH created AS (INSERT INTO organizations(id,name) VALUES(:'id',:'name') RETURNING id,name)
 SELECT row_to_json(created) FROM created;`, map[string]string{"id": req.ID, "name": req.Name})
}

type quota struct {
	CPU      int    `json:"max_cpu"`
	MemoryMB int64  `json:"max_memory_mb"`
	Machines int    `json:"max_machines"`
	Disk     *int64 `json:"max_disk_gb,omitempty"`
}

func (p Postgres) SetQuota(ctx context.Context, tenant string, req quota) (json.RawMessage, error) {
	return p.Query(ctx, `WITH changed AS (
 INSERT INTO quotas(organization_id,max_cpu,max_memory_mb,max_machines,max_disk_gb)
 SELECT id,:'cpu'::int,:'memory'::bigint,:'machines'::int,NULLIF(:'disk','')::bigint FROM organizations WHERE id=:'tenant'
 ON CONFLICT(organization_id) DO UPDATE SET
 max_cpu=EXCLUDED.max_cpu,max_memory_mb=EXCLUDED.max_memory_mb,max_machines=EXCLUDED.max_machines,max_disk_gb=EXCLUDED.max_disk_gb
 RETURNING *) SELECT row_to_json(changed) FROM changed;`,
		map[string]string{"tenant": tenant, "cpu": fmt.Sprint(req.CPU), "memory": fmt.Sprint(req.MemoryMB), "machines": fmt.Sprint(req.Machines), "disk": optionalInt(req.Disk)})
}

type tenantKey struct {
	UserID    string    `json:"user_id,omitempty"`
	ID        string    `json:"id"`
	SHA256    string    `json:"sha256"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (p Postgres) RegisterKey(ctx context.Context, tenant string, req tenantKey) (json.RawMessage, error) {
	return p.Query(ctx, `WITH inserted AS (
 INSERT INTO api_keys(id,organization_id,sha256,expires_at)
 SELECT :'id',id,:'digest',:'expiry'::timestamptz FROM organizations WHERE id=:'tenant'
 RETURNING id,organization_id,expires_at) SELECT row_to_json(inserted) FROM inserted;`,
		map[string]string{"tenant": tenant, "id": req.ID, "digest": req.SHA256, "expiry": req.ExpiresAt.UTC().Format(time.RFC3339)})
}

func (p Postgres) RevokeKey(ctx context.Context, tenant, id string) (json.RawMessage, error) {
	return p.Query(ctx, `WITH revoked AS (
 UPDATE api_keys SET revoked_at=COALESCE(revoked_at,now())
 WHERE id=:'id' AND organization_id=:'tenant' RETURNING id,organization_id,revoked_at)
 SELECT row_to_json(revoked) FROM revoked;`, map[string]string{"tenant": tenant, "id": id})
}

type enrollment struct {
	ID       string `json:"id"`
	SHA256   string `json:"sha256"`
	CPU      int    `json:"total_cpu"`
	MemoryMB int64  `json:"total_memory_mb"`
	Endpoint string `json:"endpoint,omitempty"`
	Disk     *int64 `json:"total_disk_gb,omitempty"`
}

func (p Postgres) Enroll(ctx context.Context, req enrollment) (json.RawMessage, error) {
	return p.Query(ctx, `WITH written AS (
 INSERT INTO nodes(id,endpoint,token_reference,token_sha256,total_cpu,total_memory_mb,total_disk_gb,last_heartbeat,enabled)
 VALUES(:'id',:'endpoint','sha256',:'digest',:'cpu'::int,:'memory'::bigint,NULLIF(:'disk','')::bigint,'-infinity',true)
 ON CONFLICT(id) DO UPDATE SET token_sha256=EXCLUDED.token_sha256,token_reference=EXCLUDED.token_reference,
 enabled=true,total_cpu=EXCLUDED.total_cpu,total_memory_mb=EXCLUDED.total_memory_mb,total_disk_gb=EXCLUDED.total_disk_gb,last_heartbeat='-infinity',
 endpoint=EXCLUDED.endpoint
 WHERE nodes.reserved_cpu<=EXCLUDED.total_cpu AND nodes.reserved_memory_mb<=EXCLUDED.total_memory_mb
 AND (EXCLUDED.total_disk_gb IS NULL OR nodes.reserved_disk_gb<=EXCLUDED.total_disk_gb)
 AND NOT EXISTS (SELECT 1 FROM hosted_recoveries h WHERE h.source_node=nodes.id)
 RETURNING id,total_cpu,total_memory_mb,total_disk_gb,enabled) SELECT row_to_json(written) FROM written;`,
		map[string]string{"id": req.ID, "digest": req.SHA256, "cpu": fmt.Sprint(req.CPU), "memory": fmt.Sprint(req.MemoryMB), "endpoint": req.Endpoint, "disk": optionalInt(req.Disk)})
}

func (p Postgres) DisableNode(ctx context.Context, id string) (json.RawMessage, error) {
	return p.Query(ctx, `WITH stopped AS (UPDATE nodes SET enabled=false WHERE id=:'id' RETURNING id,enabled)
 SELECT row_to_json(stopped) FROM stopped;`, map[string]string{"id": id})
}

func (p Postgres) Heartbeat(ctx context.Context, id, digest string) (bool, error) {
	result, err := p.Query(ctx, `WITH changed AS (
 UPDATE nodes SET last_heartbeat=clock_timestamp() WHERE id=:'id' AND enabled AND token_sha256=:'digest' RETURNING id
 ) SELECT to_json(EXISTS (SELECT 1 FROM changed));`, map[string]string{"id": id, "digest": digest})
	return string(result) == "true", err
}

func (p Postgres) Reserve(ctx context.Context, tenant, id, job, key string, request api.CreateRequest) (placement, error) {
	var result placement
	spec, err := json.Marshal(request)
	if err != nil {
		return result, err
	}
	digest := sha256.Sum256(spec)
	raw, err := p.Query(ctx, `SELECT hosted_reserve(:'tenant',:'id',:'job',:'key',:'digest',:'spec'::jsonb);`,
		map[string]string{"tenant": tenant, "id": id, "job": job, "key": key, "digest": hex.EncodeToString(digest[:]), "spec": string(spec)})
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(raw, &result)
	return result, err
}

func (p Postgres) Enqueue(ctx context.Context, tenant, id, job, action, key string) (placement, error) {
	var result placement
	raw, err := p.Query(ctx, `SELECT hosted_enqueue(:'tenant',:'id',:'job',:'action',:'key');`,
		map[string]string{"tenant": tenant, "id": id, "job": job, "action": action, "key": key})
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(raw, &result)
	return result, err
}

func (p Postgres) Claim(ctx context.Context, node, digest, lease string) (*Job, error) {
	raw, err := p.Query(ctx, `WITH enrolled AS (
 SELECT id FROM nodes WHERE id=:'node' AND enabled AND token_sha256=:'digest'
 ), ready AS (
 SELECT j.id FROM hosted_jobs j JOIN machines m ON m.id=j.machine_id
 JOIN enrolled n ON n.id=m.node_id
 WHERE j.state='QUEUED' OR (j.state='LEASED' AND j.lease_expires_at<=clock_timestamp())
 ORDER BY j.created_at,j.id LIMIT 1 FOR UPDATE OF j SKIP LOCKED
 ), leased AS (
 UPDATE hosted_jobs SET state='LEASED',lease_id=:'lease',lease_expires_at=clock_timestamp()+CASE WHEN action IN ('recover','create') THEN interval '1 hour' ELSE interval '3 minutes' END,
 attempts=attempts+1 WHERE id=(SELECT id FROM ready) RETURNING *
 )
 SELECT CASE WHEN NOT EXISTS(SELECT 1 FROM enrolled) THEN '"unauthorized"'::jsonb ELSE (
 SELECT jsonb_build_object('id',j.id,'lease',j.lease_id,'action',j.action,'machine_id',j.machine_id,
 'tenant',m.organization_id,'request',j.request - 'backup_id' - 'disk_gb','backup_id',j.request->>'backup_id','disk_gb',j.request->'disk_gb') FROM leased j JOIN machines m ON m.id=j.machine_id
 ) END;`, map[string]string{"node": node, "digest": digest, "lease": lease})
	if err != nil {
		return nil, err
	}
	if string(raw) == `"unauthorized"` {
		return nil, errUnauthorized
	}
	var job *Job
	err = json.Unmarshal(raw, &job)
	return job, err
}

func (p Postgres) Complete(ctx context.Context, node, digest, job string, result JobResult) (string, error) {
	raw, err := p.Query(ctx, `SELECT hosted_complete(:'node',:'digest',:'job',:'lease',:'state',:'gen'::bigint)->'result';`,
		map[string]string{"node": node, "digest": digest, "job": job, "lease": result.Lease,
			"state": string(result.State), "gen": fmt.Sprint(result.Generation)})
	if err != nil {
		return "", err
	}
	var status string
	err = json.Unmarshal(raw, &status)
	return status, err
}

func optionalInt(value *int64) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(*value)
}
