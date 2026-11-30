package machine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/internal/storage"
	"github.com/MosetiReagan/runstead/pkg/api"
)

type Query func(context.Context, string, map[string]string) (json.RawMessage, error)

type PostgresStore struct {
	local     *Store
	query     Query
	namespace string
}

const databaseMarker = ".postgres-namespace"

func (s *Store) CheckLocalMode() error {
	_, err := os.Lstat(filepath.Join(s.root, databaseMarker))
	if err == nil {
		return errors.New("runtime metadata has moved to PostgreSQL")
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func OpenPostgres(ctx context.Context, local *Store, query Query, namespace string, importFiles bool) (*PostgresStore, error) {
	if !security.ID(namespace) || query == nil {
		return nil, errors.New("invalid runtime metadata namespace")
	}
	marker := filepath.Join(local.root, databaseMarker)
	active, err := os.ReadFile(marker)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if len(active) > 0 && string(active) != namespace {
		return nil, errors.New("metadata directory belongs to a different PostgreSQL namespace")
	}
	store := &PostgresStore{local: local, query: query, namespace: namespace}
	ownerPath := filepath.Join(local.root, ".postgres-owner")
	owner, err := os.ReadFile(ownerPath)
	if errors.Is(err, os.ErrNotExist) && len(active) == 0 {
		id, err := security.RandomID()
		if err != nil {
			return nil, err
		}
		owner = []byte(id)
		err = storage.WritePrivateFile(ownerPath, owner)
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if !security.ID(string(owner)) {
		return nil, errors.New("invalid runtime metadata owner")
	}
	data, err := store.sql(ctx, `WITH claimed AS (
 INSERT INTO runtime_namespaces(namespace,owner) VALUES(@namespace,@owner)
 ON CONFLICT(namespace) DO UPDATE SET owner=EXCLUDED.owner WHERE runtime_namespaces.owner=EXCLUDED.owner
 RETURNING namespace
 ) SELECT to_json(EXISTS(SELECT 1 FROM claimed));`, map[string]string{"owner": string(owner)})
	if err != nil || string(data) != "true" {
		return nil, errors.Join(err, errors.New("could not claim PostgreSQL metadata namespace"))
	}
	if len(active) != 0 {
		return store, nil
	}
	machines, err := local.List(ctx, "")
	if err != nil {
		return nil, err
	}
	if len(machines) > 0 && !importFiles {
		return nil, errors.New("existing file metadata requires import_files on the first PostgreSQL start")
	}
	for _, m := range machines {
		if err := store.importMachine(ctx, m); err != nil {
			return nil, err
		}
	}
	if err := storage.WritePrivateFile(marker, []byte(namespace)); err != nil {
		return nil, err
	}
	return store, nil
}

func (p *PostgresStore) importMachine(ctx context.Context, m api.Machine) error {
	vars, err := machineValues(m)
	if err != nil {
		return err
	}
	if _, err := p.sql(ctx, `WITH inserted AS (
 INSERT INTO runtime_machine_records(namespace,machine_id,tenant,generation,record)
 VALUES(@namespace,@id,@tenant,@version::bigint,@record::jsonb)
 ON CONFLICT DO NOTHING RETURNING machine_id
 ) SELECT to_json(EXISTS(SELECT 1 FROM inserted));`, vars); err != nil {
		return err
	}
	dir := filepath.Dir(p.local.operationPath(m.ID, ""))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		key, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		op, err := p.local.Operation(ctx, m.ID, key)
		if err != nil {
			return err
		}
		if err := p.SaveOperation(ctx, m.ID, op); err != nil {
			return err
		}
	}
	return nil
}

func (p *PostgresStore) Close() error { return p.local.Close() }

func (p *PostgresStore) sql(ctx context.Context, sql string, vars map[string]string) (json.RawMessage, error) {
	vars["namespace"] = p.namespace
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return p.query(ctx, sql, vars)
}

func machineValues(m api.Machine) (map[string]string, error) {
	if !security.ID(m.Tenant) || !security.ID(m.ID) || m.Generation < 1 || m.Generation > 1<<63-1 {
		return nil, errors.New("invalid PostgreSQL machine record")
	}
	record, err := json.Marshal(m)
	return map[string]string{"id": m.ID, "tenant": m.Tenant, "version": strconv.FormatUint(m.Generation, 10), "record": string(record)}, err
}

func (p *PostgresStore) Save(ctx context.Context, m api.Machine) error {
	vars, err := machineValues(m)
	if err != nil {
		return err
	}
	raw, err := p.sql(ctx, `WITH initialized AS (
 INSERT INTO runtime_machine_records(namespace,machine_id,tenant,generation,record)
 SELECT @namespace,@id,@tenant,@version::bigint,@record::jsonb
 WHERE @version::bigint=1 ON CONFLICT DO NOTHING RETURNING machine_id
 ), changed AS (
 UPDATE runtime_machine_records SET generation=@version::bigint, record=@record::jsonb
 WHERE namespace=@namespace AND machine_id=@id AND tenant=@tenant
 AND generation=@version::bigint-1 RETURNING machine_id
 ) SELECT to_json(EXISTS(SELECT 1 FROM initialized UNION ALL SELECT 1 FROM changed));`, vars)
	if err == nil && string(raw) != "true" {
		return errors.New("runtime metadata generation conflict")
	}
	return err
}

func (p *PostgresStore) Get(ctx context.Context, id, tenant string) (api.Machine, error) {
	var m api.Machine
	if !security.ID(id) {
		return m, ErrNotFound
	}
	raw, err := p.sql(ctx, `SELECT record FROM runtime_machine_records
 WHERE namespace=@namespace AND machine_id=@id AND (@tenant='' OR tenant=@tenant);`,
		map[string]string{"id": id, "tenant": tenant})
	if err != nil {
		return m, err
	}
	if string(raw) == "null" {
		return m, ErrNotFound
	}
	err = json.Unmarshal(raw, &m)
	if err == nil && (m.ID != id || (tenant != "" && m.Tenant != tenant)) {
		err = errors.New("runtime metadata identity mismatch")
	}
	return m, err
}

func (p *PostgresStore) List(ctx context.Context, tenant string) ([]api.Machine, error) {
	raw, err := p.sql(ctx, `SELECT COALESCE(jsonb_agg(record ORDER BY machine_id),'[]'::jsonb)
 FROM runtime_machine_records WHERE namespace=@namespace AND (@tenant='' OR tenant=@tenant);`,
		map[string]string{"tenant": tenant})
	if err != nil {
		return nil, err
	}
	var machines []api.Machine
	err = json.Unmarshal(raw, &machines)
	return machines, err
}

func (p *PostgresStore) ListPage(ctx context.Context, tenant, after string, count int) ([]api.Machine, error) {
	raw, err := p.sql(ctx, `SELECT COALESCE(jsonb_agg(record ORDER BY machine_id COLLATE "C"),'[]'::jsonb)
 FROM (SELECT record,machine_id FROM runtime_machine_records
 WHERE namespace=@namespace AND tenant=@tenant AND machine_id COLLATE "C">@after
 ORDER BY machine_id COLLATE "C" LIMIT @count::int) page;`,
		map[string]string{"tenant": tenant, "after": after, "count": fmt.Sprint(count)})
	if err != nil {
		return nil, err
	}
	var machines []api.Machine
	err = json.Unmarshal(raw, &machines)
	return machines, err
}

func (p *PostgresStore) Operation(ctx context.Context, id, keyHash string) (api.Operation, error) {
	var op api.Operation
	if !security.ID(id) || !validOperationKey(keyHash) {
		return op, ErrOperationNotFound
	}
	raw, err := p.sql(ctx, `SELECT record FROM runtime_operation_records
 WHERE namespace=@namespace AND machine_id=@id AND key_hash=@hash;`,
		map[string]string{"id": id, "hash": keyHash})
	if err != nil {
		return op, err
	}
	if string(raw) == "null" {
		return op, ErrOperationNotFound
	}
	err = json.Unmarshal(raw, &op)
	if err == nil && op.KeyHash != keyHash {
		err = errors.New("operation key hash mismatch")
	}
	return op, err
}

func (p *PostgresStore) SaveOperation(ctx context.Context, id string, op api.Operation) error {
	if !security.ID(id) || !validOperationKey(op.KeyHash) || !security.ID(op.ID) ||
		(op.Status != "SUCCEEDED" && op.Status != "FAILED") {
		return errors.New("invalid completed operation")
	}
	data, err := json.Marshal(op)
	if err != nil {
		return err
	}
	raw, err := p.sql(ctx, `WITH written AS (
 INSERT INTO runtime_operation_records(namespace,machine_id,key_hash,updated_at,record)
 VALUES(@namespace,@id,@hash,@updated::timestamptz,@record::jsonb)
 ON CONFLICT(namespace,machine_id,key_hash) DO UPDATE SET record=EXCLUDED.record
 WHERE runtime_operation_records.record=EXCLUDED.record RETURNING 1
 ) SELECT to_json(EXISTS(SELECT 1 FROM written));`, map[string]string{"id": id, "hash": op.KeyHash,
		"updated": op.UpdatedAt.UTC().Format(time.RFC3339Nano), "record": string(data)})
	if err == nil && string(raw) != "true" {
		return errors.New("completed operation already has a different result")
	}
	return err
}

func (p *PostgresStore) Operations(ctx context.Context, id string, limit int) ([]api.Operation, error) {
	if !security.ID(id) || limit < 1 || limit > 500 {
		return nil, errors.New("invalid operation history request")
	}
	raw, err := p.sql(ctx, `SELECT COALESCE(jsonb_agg(record - 'key_hash' ORDER BY updated_at DESC, key_hash),'[]'::jsonb)
 FROM (SELECT record,updated_at,key_hash FROM runtime_operation_records
 WHERE namespace=@namespace AND machine_id=@id ORDER BY updated_at DESC, key_hash LIMIT @limit::int) selected;`,
		map[string]string{"id": id, "limit": fmt.Sprint(limit)})
	if err != nil {
		return nil, err
	}
	var operations []api.Operation
	err = json.Unmarshal(raw, &operations)
	return operations, err
}
