BEGIN;

ALTER TABLE hosted_jobs DROP CONSTRAINT IF EXISTS hosted_jobs_action_check;
ALTER TABLE hosted_jobs ADD CONSTRAINT hosted_jobs_action_check
    CHECK (action IN ('create', 'start', 'stop', 'restart', 'delete'));
ALTER TABLE machines ADD COLUMN IF NOT EXISTS node_generation bigint NOT NULL DEFAULT 0;
ALTER TABLE machines ADD COLUMN IF NOT EXISTS metered_milliseconds bigint NOT NULL DEFAULT 0;
ALTER TABLE machines ADD COLUMN IF NOT EXISTS last_usage_report timestamptz;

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
        (job.action IN ('create', 'start', 'restart') AND result_state = 'RUNNING') OR
        (job.action = 'stop' AND result_state = 'STOPPED') OR
        (job.action = 'delete' AND result_state = 'DESTROYED')
    )) THEN
        RETURN jsonb_build_object('result', 'invalid');
    END IF;

    UPDATE hosted_jobs SET state = CASE WHEN result_state = 'FAILED' THEN 'FAILED' ELSE 'DONE' END,
        completed_at = clock_timestamp() WHERE id = job_key;
    UPDATE machines SET state = result_state, generation = GREATEST(generation + 1, local_generation),
        node_generation = GREATEST(node_generation, local_generation), updated_at = clock_timestamp() WHERE id = machine.id;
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

CREATE OR REPLACE FUNCTION hosted_observe(
    node_key text, node_digest text, report jsonb
) RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE
    observed record;
    current machines%ROWTYPE;
    difference bigint;
    start_at timestamptz;
    end_at timestamptz;
    usage_id bigint;
    pending boolean;
    released_cpu integer := 0;
    released_memory bigint := 0;
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM nodes n WHERE n.id = node_key AND n.enabled AND n.token_sha256 = node_digest
    ) THEN
        RETURN false;
    END IF;

    FOR observed IN
        SELECT * FROM jsonb_to_recordset(report)
        AS item(machine_id text, generation bigint, state text, runtime_milliseconds bigint)
        ORDER BY item.machine_id
    LOOP
        SELECT m.* INTO current FROM machines m
        WHERE m.id = observed.machine_id AND m.node_id = node_key FOR UPDATE;
        IF NOT FOUND OR observed.generation < current.node_generation
            OR (current.state = 'DESTROYED' AND observed.state <> 'DESTROYED') THEN
            CONTINUE;
        END IF;

        end_at := clock_timestamp();
        IF observed.runtime_milliseconds >
            greatest(0, extract(epoch FROM end_at - current.created_at + interval '2 minutes') * 1000) THEN
            CONTINUE;
        END IF;
        difference := greatest(0, observed.runtime_milliseconds - current.metered_milliseconds);
        IF difference > 0 THEN
            start_at := COALESCE(current.last_usage_report, current.created_at);
            end_at := greatest(end_at, start_at + interval '1 microsecond');
            INSERT INTO usage_records(organization_id, machine_id, period_start, period_end,
                cpu_milliseconds, memory_mb_milliseconds)
            VALUES(current.organization_id, current.id, start_at, end_at,
                difference * (current.resources->>'cpu')::integer,
                difference * (current.resources->>'memory_mb')::bigint)
            RETURNING id INTO usage_id;
            INSERT INTO billing_outbox(organization_id, usage_record_id, payload)
            SELECT u.organization_id, u.id, to_jsonb(u) FROM usage_records u WHERE u.id = usage_id;
        END IF;

        SELECT EXISTS (SELECT 1 FROM hosted_jobs j WHERE j.machine_id = current.id AND j.state IN ('QUEUED','LEASED'))
        INTO pending;
        IF NOT pending AND observed.state <> current.state THEN
            IF observed.state = 'DESTROYED' THEN
                released_cpu := released_cpu + (current.resources->>'cpu')::integer;
                released_memory := released_memory + (current.resources->>'memory_mb')::bigint;
            END IF;
            UPDATE machines SET state = observed.state,
                generation = GREATEST(generation + 1, observed.generation),
                updated_at = end_at WHERE id = current.id;
        END IF;
        UPDATE machines SET node_generation = greatest(node_generation, observed.generation),
            metered_milliseconds = greatest(metered_milliseconds, observed.runtime_milliseconds),
            last_usage_report = CASE WHEN difference > 0 THEN end_at ELSE last_usage_report END
        WHERE id = current.id;
    END LOOP;
    IF released_cpu > 0 THEN
        UPDATE nodes SET reserved_cpu = reserved_cpu - released_cpu,
            reserved_memory_mb = reserved_memory_mb - released_memory
        WHERE id = node_key;
    END IF;
    RETURN true;
END;
$$;

INSERT INTO schema_migrations(version) VALUES(3) ON CONFLICT DO NOTHING;
COMMIT;
