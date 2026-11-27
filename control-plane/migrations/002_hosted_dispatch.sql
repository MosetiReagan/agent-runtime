BEGIN;

ALTER TABLE nodes ADD COLUMN IF NOT EXISTS token_sha256 char(64) UNIQUE;

CREATE TABLE IF NOT EXISTS hosted_jobs (
    id text PRIMARY KEY,
    machine_id text NOT NULL REFERENCES machines(id),
    action text NOT NULL CHECK (action IN ('create', 'start', 'stop', 'delete')),
    request jsonb NOT NULL DEFAULT '{}',
    idempotency_key text,
    state text NOT NULL DEFAULT 'QUEUED' CHECK (state IN ('QUEUED', 'LEASED', 'DONE', 'FAILED')),
    lease_id text,
    lease_expires_at timestamptz,
    attempts integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS hosted_jobs_one_active
    ON hosted_jobs(machine_id) WHERE state IN ('QUEUED', 'LEASED');
CREATE UNIQUE INDEX IF NOT EXISTS hosted_jobs_idempotency
    ON hosted_jobs(machine_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS hosted_jobs_ready
    ON hosted_jobs(created_at, id) WHERE state IN ('QUEUED', 'LEASED');

CREATE OR REPLACE FUNCTION hosted_machine(entry machines) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT jsonb_build_object(
        'id', entry.id, 'node_id', entry.node_id, 'state', entry.state,
        'generation', entry.generation, 'resources', entry.resources,
        'template', entry.metadata->>'template',
        'persistence', COALESCE(entry.metadata->'persistence', 'false'::jsonb),
        'created_at', entry.created_at, 'updated_at', entry.updated_at);
$$;

CREATE OR REPLACE FUNCTION hosted_reserve(
    tenant_id text, new_id text, job_id text, request_key text, digest text, spec jsonb
) RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
    quota quotas%ROWTYPE;
    machine machines%ROWTYPE;
    node_key text;
    requested_cpu integer := (spec->'resources'->>'cpu')::integer;
    requested_memory bigint := (spec->'resources'->>'memory_mb')::bigint;
    used_cpu bigint;
    used_memory bigint;
    machine_count bigint;
BEGIN
    SELECT q.* INTO quota FROM quotas q WHERE q.organization_id = tenant_id FOR UPDATE;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('result', 'quota');
    END IF;

    SELECT m.* INTO machine FROM machines m
    WHERE m.organization_id = tenant_id AND m.idempotency_key = request_key;
    IF FOUND THEN
        IF machine.request_digest <> digest THEN
            RETURN jsonb_build_object('result', 'conflict');
        END IF;
        RETURN jsonb_build_object('result', 'existing', 'machine', hosted_machine(machine));
    END IF;

    SELECT count(*), COALESCE(sum((m.resources->>'cpu')::bigint), 0),
        COALESCE(sum((m.resources->>'memory_mb')::bigint), 0)
    INTO machine_count, used_cpu, used_memory
    FROM machines m WHERE m.organization_id = tenant_id AND m.state <> 'DESTROYED';
    IF machine_count >= quota.max_machines OR used_cpu + requested_cpu > quota.max_cpu
        OR used_memory + requested_memory > quota.max_memory_mb THEN
        RETURN jsonb_build_object('result', 'quota');
    END IF;

    SELECT n.id INTO node_key FROM nodes n
    WHERE n.enabled AND n.token_sha256 IS NOT NULL
        AND n.last_heartbeat > clock_timestamp() - interval '30 seconds'
        AND n.total_cpu - n.reserved_cpu >= requested_cpu
        AND n.total_memory_mb - n.reserved_memory_mb >= requested_memory
    ORDER BY n.reserved_cpu, n.id LIMIT 1 FOR UPDATE OF n SKIP LOCKED;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('result', 'capacity');
    END IF;

    UPDATE nodes
    SET reserved_cpu = reserved_cpu + requested_cpu, reserved_memory_mb = reserved_memory_mb + requested_memory
    WHERE id = node_key;
    INSERT INTO machines(id, organization_id, node_id, state, resources, metadata, idempotency_key, request_digest)
    VALUES(new_id, tenant_id, node_key, 'CREATING', spec->'resources', spec, request_key, digest)
    RETURNING * INTO machine;
    INSERT INTO hosted_jobs(id, machine_id, action, request) VALUES(job_id, new_id, 'create', spec);
    INSERT INTO audit_events(organization_id, actor_id, action, resource_id, request_id)
    VALUES(tenant_id, 'tenant-api', 'queue-create', new_id, job_id);
    RETURN jsonb_build_object('result', 'queued', 'machine', hosted_machine(machine));
END;
$$;

CREATE OR REPLACE FUNCTION hosted_enqueue(
    tenant_id text, machine_key text, job_key text, operation text, client_key text
) RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
    machine machines%ROWTYPE;
    prior hosted_jobs%ROWTYPE;
BEGIN
    SELECT m.* INTO machine FROM machines m
    WHERE m.id = machine_key AND m.organization_id = tenant_id FOR UPDATE;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('result', 'missing');
    END IF;

    IF client_key <> '' THEN
        SELECT j.* INTO prior FROM hosted_jobs j
        WHERE j.machine_id = machine_key AND j.idempotency_key = client_key;
        IF FOUND THEN
            IF prior.action <> operation THEN
                RETURN jsonb_build_object('result', 'conflict');
            END IF;
            RETURN jsonb_build_object('result', 'existing', 'machine', hosted_machine(machine));
        END IF;
    END IF;

    SELECT j.* INTO prior FROM hosted_jobs j
    WHERE j.machine_id = machine_key AND j.state IN ('QUEUED', 'LEASED');
    IF FOUND THEN
        IF prior.action <> operation OR client_key <> '' THEN
            RETURN jsonb_build_object('result', 'conflict');
        END IF;
        RETURN jsonb_build_object('result', 'queued', 'machine', hosted_machine(machine));
    END IF;

    IF machine.state = 'DESTROYED' THEN
        IF operation = 'delete' THEN
            RETURN jsonb_build_object('result', 'existing', 'machine', hosted_machine(machine));
        END IF;
        RETURN jsonb_build_object('result', 'conflict');
    END IF;

    INSERT INTO hosted_jobs(id, machine_id, action, idempotency_key)
    VALUES(job_key, machine_key, operation, NULLIF(client_key, ''));
    INSERT INTO audit_events(organization_id, actor_id, action, resource_id, request_id)
    VALUES(tenant_id, 'tenant-api', 'queue-' || operation, machine_key, job_key);
    RETURN jsonb_build_object('result', 'queued', 'machine', hosted_machine(machine));
END;
$$;

CREATE OR REPLACE FUNCTION hosted_complete(
    node_key text, node_digest text, job_key text, lease_key text, result_state text, local_generation bigint
) RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
    machine machines%ROWTYPE;
    job hosted_jobs%ROWTYPE;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM nodes n WHERE n.id = node_key AND n.enabled AND n.token_sha256 = node_digest) THEN
        RETURN jsonb_build_object('result', 'unauthorized');
    END IF;

    SELECT m.* INTO machine FROM machines m JOIN hosted_jobs j ON j.machine_id = m.id
    WHERE j.id = job_key AND m.node_id = node_key FOR UPDATE OF m;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('result', 'stale');
    END IF;
    SELECT j.* INTO job FROM hosted_jobs j WHERE j.id = job_key FOR UPDATE;
    IF job.lease_id IS DISTINCT FROM lease_key THEN
        RETURN jsonb_build_object('result', 'stale');
    END IF;
    IF job.state IN ('DONE', 'FAILED') THEN
        RETURN jsonb_build_object('result', 'recorded');
    END IF;
    IF job.state <> 'LEASED' OR (result_state <> 'FAILED' AND NOT (
        (job.action IN ('create', 'start') AND result_state = 'RUNNING') OR
        (job.action = 'stop' AND result_state = 'STOPPED') OR
        (job.action = 'delete' AND result_state = 'DESTROYED')
    )) THEN
        RETURN jsonb_build_object('result', 'invalid');
    END IF;

    UPDATE hosted_jobs SET state = CASE WHEN result_state = 'FAILED' THEN 'FAILED' ELSE 'DONE' END,
        completed_at = clock_timestamp() WHERE id = job_key;
    UPDATE machines SET state = result_state, generation = GREATEST(generation + 1, local_generation),
        updated_at = clock_timestamp() WHERE id = machine.id;
    IF result_state = 'DESTROYED' THEN
        UPDATE nodes SET reserved_cpu = reserved_cpu - (machine.resources->>'cpu')::integer,
            reserved_memory_mb = reserved_memory_mb - (machine.resources->>'memory_mb')::bigint
        WHERE id = node_key;
    END IF;
    INSERT INTO audit_events(organization_id, actor_id, action, resource_id, request_id, details)
    VALUES(machine.organization_id, node_key, 'complete-' || job.action, machine.id, job_key,
        jsonb_build_object('state', result_state));
    RETURN jsonb_build_object('result', 'recorded');
END;
$$;

INSERT INTO schema_migrations(version) VALUES(2) ON CONFLICT DO NOTHING;
COMMIT;
