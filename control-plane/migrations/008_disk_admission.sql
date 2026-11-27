BEGIN;

ALTER TABLE nodes ADD COLUMN IF NOT EXISTS total_disk_gb bigint CHECK(total_disk_gb>0);
ALTER TABLE nodes ADD COLUMN IF NOT EXISTS reserved_disk_gb bigint NOT NULL DEFAULT 0 CHECK(reserved_disk_gb>=0);
ALTER TABLE quotas ADD COLUMN IF NOT EXISTS max_disk_gb bigint CHECK(max_disk_gb>=0);
UPDATE nodes n SET reserved_disk_gb=COALESCE((SELECT sum((m.resources->>'disk_gb')::bigint)
    FROM machines m WHERE m.node_id=n.id AND m.state<>'DESTROYED'),0);
ALTER TABLE hosted_jobs DROP CONSTRAINT IF EXISTS hosted_jobs_action_check;
ALTER TABLE hosted_jobs ADD CONSTRAINT hosted_jobs_action_check
    CHECK(action IN ('create','start','stop','restart','delete','recover','resize'));

CREATE OR REPLACE FUNCTION hosted_machine(entry machines) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT jsonb_build_object(
        'id', entry.id, 'node_id', entry.node_id, 'state', entry.state,
        'generation', entry.generation, 'resources', entry.resources, 'ports', COALESCE(entry.metadata->'ports','[]'::jsonb),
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
    requested_disk bigint := (spec->'resources'->>'disk_gb')::bigint;
    used_disk bigint;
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
        COALESCE(sum((m.resources->>'memory_mb')::bigint), 0),
        COALESCE(sum((m.resources->>'disk_gb')::bigint), 0)
    INTO machine_count, used_cpu, used_memory, used_disk
    FROM machines m WHERE m.organization_id = tenant_id AND m.state <> 'DESTROYED';
    IF machine_count >= quota.max_machines OR used_cpu + requested_cpu > quota.max_cpu
        OR used_memory + requested_memory > quota.max_memory_mb
        OR (quota.max_disk_gb IS NOT NULL AND used_disk + requested_disk > quota.max_disk_gb) THEN
        RETURN jsonb_build_object('result', 'quota');
    END IF;

    SELECT n.id INTO node_key FROM nodes n
    WHERE n.enabled AND n.token_sha256 IS NOT NULL
        AND n.last_heartbeat > clock_timestamp() - interval '30 seconds'
        AND n.total_cpu - n.reserved_cpu >= requested_cpu
        AND n.total_memory_mb - n.reserved_memory_mb >= requested_memory
        AND (n.total_disk_gb IS NULL OR n.total_disk_gb-n.reserved_disk_gb>=requested_disk)
    ORDER BY n.reserved_cpu, n.id LIMIT 1 FOR UPDATE OF n SKIP LOCKED;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('result', 'capacity');
    END IF;

    UPDATE nodes
    SET reserved_cpu = reserved_cpu + requested_cpu, reserved_memory_mb = reserved_memory_mb + requested_memory,
        reserved_disk_gb = reserved_disk_gb + requested_disk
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
        (job.action IN ('create', 'start', 'restart', 'recover') AND result_state = 'RUNNING') OR
        (job.action = 'stop' AND result_state = 'STOPPED') OR
        (job.action = 'delete' AND result_state = 'DESTROYED') OR
        (job.action = 'resize' AND result_state IN ('RUNNING','STOPPED'))
    )) THEN
        RETURN jsonb_build_object('result', 'invalid');
    END IF;

    UPDATE hosted_jobs SET state = CASE WHEN result_state = 'FAILED' THEN 'FAILED' ELSE 'DONE' END,
        completed_at = clock_timestamp() WHERE id = job_key;
    UPDATE machines SET state = result_state, generation = GREATEST(generation + 1, local_generation),
        node_generation = GREATEST(node_generation, local_generation), updated_at = clock_timestamp() WHERE id = machine.id;
    IF result_state = 'DESTROYED' THEN
        UPDATE nodes SET reserved_cpu = reserved_cpu - (machine.resources->>'cpu')::integer,
            reserved_memory_mb = reserved_memory_mb - (machine.resources->>'memory_mb')::bigint,
            reserved_disk_gb = reserved_disk_gb - (machine.resources->>'disk_gb')::bigint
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
    reported_runtime bigint;
    start_at timestamptz;
    end_at timestamptz;
    usage_id bigint;
    pending boolean;
    released_cpu integer := 0;
    released_memory bigint := 0;
    released_disk bigint := 0;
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
        reported_runtime := current.usage_epoch_start + observed.runtime_milliseconds;
        IF reported_runtime >
            greatest(0, extract(epoch FROM end_at - current.created_at + interval '2 minutes') * 1000) THEN
            CONTINUE;
        END IF;
        difference := greatest(0, reported_runtime - current.metered_milliseconds);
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
                released_disk := released_disk + (current.resources->>'disk_gb')::bigint;
            END IF;
            UPDATE machines SET state = observed.state,
                generation = GREATEST(generation + 1, observed.generation),
                updated_at = end_at WHERE id = current.id;
        END IF;
        UPDATE machines SET node_generation = greatest(node_generation, observed.generation),
            metered_milliseconds = greatest(metered_milliseconds, reported_runtime),
            last_usage_report = CASE WHEN difference > 0 THEN end_at ELSE last_usage_report END
        WHERE id = current.id;
    END LOOP;
    IF released_cpu > 0 THEN
        UPDATE nodes SET reserved_cpu = reserved_cpu - released_cpu,
            reserved_memory_mb = reserved_memory_mb - released_memory,
            reserved_disk_gb = reserved_disk_gb - released_disk
        WHERE id = node_key;
    END IF;
    RETURN true;
END;
$$;

CREATE OR REPLACE FUNCTION hosted_recover(
    machine_key text, job_key text, client_key text, from_node text, to_node text,
    archive_key text, fence text
) RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
    current machines%ROWTYPE;
    prior hosted_recoveries%ROWTYPE;
    previous_attempt hosted_jobs%ROWTYPE;
    origin nodes%ROWTYPE;
    destination nodes%ROWTYPE;
    cpu integer;
    memory bigint;
    disk bigint;
    moving boolean;
BEGIN
    SELECT m.* INTO current FROM machines m WHERE m.id=machine_key FOR UPDATE;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('result','missing');
    END IF;

    SELECT j.* INTO previous_attempt FROM hosted_jobs j
    WHERE j.machine_id=machine_key AND j.idempotency_key=client_key;
    IF FOUND THEN
        SELECT h.* INTO prior FROM hosted_recoveries h WHERE h.job_id=previous_attempt.id;
        IF NOT FOUND OR prior.source_node<>from_node OR prior.target_node<>to_node OR
            prior.backup_id<>archive_key OR prior.fencing_reference<>fence THEN
            RETURN jsonb_build_object('result','conflict');
        END IF;
        RETURN jsonb_build_object('result','existing','machine',hosted_machine(current));
    END IF;

    IF current.state='DESTROYED' OR from_node=to_node OR current.metadata->>'template' IS NULL THEN
        RETURN jsonb_build_object('result','conflict');
    END IF;

    -- Using the same node row order avoids deadlocks between simultaneous moves.
    PERFORM n.id FROM nodes n WHERE n.id IN (from_node,to_node) ORDER BY n.id FOR UPDATE;
    SELECT n.* INTO origin FROM nodes n WHERE n.id=from_node;
    IF NOT FOUND OR origin.enabled THEN
        RETURN jsonb_build_object('result','fencing');
    END IF;
    SELECT n.* INTO destination FROM nodes n WHERE n.id=to_node;
    IF NOT FOUND OR NOT destination.enabled OR destination.token_sha256 IS NULL OR
        destination.last_heartbeat<=clock_timestamp()-interval '30 seconds' THEN
        RETURN jsonb_build_object('result','capacity');
    END IF;

    moving := current.node_id=from_node;
    IF moving THEN
        IF EXISTS (SELECT 1 FROM hosted_recoveries h WHERE h.machine_id=machine_key
            AND (h.source_node=to_node OR h.target_node=to_node)) THEN
            RETURN jsonb_build_object('result','conflict');
        END IF;
        cpu := (current.resources->>'cpu')::integer;
        memory := (current.resources->>'memory_mb')::bigint;
        disk := (current.resources->>'disk_gb')::bigint;
        IF destination.total_cpu-destination.reserved_cpu<cpu OR
            destination.total_memory_mb-destination.reserved_memory_mb<memory OR
            (destination.total_disk_gb IS NOT NULL AND destination.total_disk_gb-destination.reserved_disk_gb<disk) THEN
            RETURN jsonb_build_object('result','capacity');
        END IF;
        UPDATE hosted_jobs SET state='FAILED',completed_at=clock_timestamp()
        WHERE machine_id=machine_key AND state IN ('QUEUED','LEASED');
        UPDATE nodes SET reserved_cpu=reserved_cpu-cpu,reserved_memory_mb=reserved_memory_mb-memory,reserved_disk_gb=reserved_disk_gb-disk
        WHERE id=from_node;
        UPDATE nodes SET reserved_cpu=reserved_cpu+cpu,reserved_memory_mb=reserved_memory_mb+memory,reserved_disk_gb=reserved_disk_gb+disk
        WHERE id=to_node;
        UPDATE machines SET node_id=to_node, node_generation=0,usage_epoch_start=metered_milliseconds
        WHERE id=machine_key;
    ELSE
        IF current.node_id IS DISTINCT FROM to_node OR current.state='RUNNING' OR
            EXISTS (SELECT 1 FROM hosted_jobs j WHERE j.machine_id=machine_key AND j.state IN ('QUEUED','LEASED')) OR
            NOT EXISTS (SELECT 1 FROM hosted_recoveries h JOIN hosted_jobs j ON j.id=h.job_id
                WHERE h.machine_id=machine_key AND h.source_node=from_node AND h.target_node=to_node AND j.state='FAILED') THEN
            RETURN jsonb_build_object('result','conflict');
        END IF;
    END IF;
    UPDATE machines SET state='RECOVERING',generation=generation+1,updated_at=clock_timestamp()
    WHERE id=machine_key RETURNING * INTO current;
    INSERT INTO hosted_jobs(id,machine_id,action,request,idempotency_key)
    VALUES(job_key,machine_key,'recover',current.metadata || jsonb_build_object('backup_id',archive_key),client_key);
    INSERT INTO hosted_recoveries(job_id,machine_id,source_node,target_node,backup_id,fencing_reference)
    VALUES(job_key,machine_key,from_node,to_node,archive_key,fence);
    INSERT INTO audit_events(organization_id,actor_id,action,resource_id,request_id,details)
    VALUES(current.organization_id,'admin','queue-fenced-recovery',machine_key,job_key,
        jsonb_build_object('source',from_node,'target',to_node,'backup_id',archive_key,'fencing_reference',fence));
    RETURN jsonb_build_object('result','queued','machine',hosted_machine(current));
END;
$$;

CREATE OR REPLACE FUNCTION hosted_resize(
    tenant_id text, machine_key text, job_key text, client_key text, requested bigint
) RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
    current machines%ROWTYPE;
    quota quotas%ROWTYPE;
    prior hosted_jobs%ROWTYPE;
    target nodes%ROWTYPE;
    previous bigint;
    growth bigint;
    used bigint;
BEGIN
    SELECT q.* INTO quota FROM quotas q WHERE q.organization_id=tenant_id FOR UPDATE;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('result','quota');
    END IF;
    SELECT m.* INTO current FROM machines m WHERE m.id=machine_key AND m.organization_id=tenant_id FOR UPDATE;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('result','missing');
    END IF;
    IF client_key<>'' THEN
        SELECT j.* INTO prior FROM hosted_jobs j WHERE j.machine_id=machine_key AND j.idempotency_key=client_key;
        IF FOUND THEN
            IF prior.action<>'resize' OR (prior.request->>'disk_gb')::bigint<>requested THEN
                RETURN jsonb_build_object('result','conflict');
            END IF;
            RETURN jsonb_build_object('result','existing','machine',hosted_machine(current));
        END IF;
    END IF;
    IF EXISTS(SELECT 1 FROM hosted_jobs j WHERE j.machine_id=machine_key AND j.state IN ('QUEUED','LEASED')) THEN
        RETURN jsonb_build_object('result','conflict');
    END IF;
    previous := (current.resources->>'disk_gb')::bigint;
    IF requested<previous OR current.state NOT IN ('RUNNING','STOPPED','FAILED') THEN
        RETURN jsonb_build_object('result','conflict');
    END IF;
    growth := requested-previous;
    IF growth=0 AND NOT EXISTS (SELECT 1 FROM hosted_jobs j WHERE j.machine_id=machine_key
        AND j.action='resize' AND j.state='FAILED' AND (j.request->>'disk_gb')::bigint=requested) THEN
        RETURN jsonb_build_object('result','existing','machine',hosted_machine(current));
    END IF;
    IF quota.max_disk_gb IS NOT NULL THEN
        SELECT COALESCE(sum((m.resources->>'disk_gb')::bigint),0) INTO used
        FROM machines m WHERE m.organization_id=tenant_id AND m.state<>'DESTROYED';
        IF used+growth>quota.max_disk_gb THEN
            RETURN jsonb_build_object('result','quota');
        END IF;
    END IF;
    SELECT n.* INTO target FROM nodes n WHERE n.id=current.node_id FOR UPDATE;
    IF NOT FOUND OR NOT target.enabled OR target.last_heartbeat<=clock_timestamp()-interval '30 seconds' OR
        (target.total_disk_gb IS NOT NULL AND target.total_disk_gb-target.reserved_disk_gb<growth) THEN
        RETURN jsonb_build_object('result','capacity');
    END IF;
    UPDATE nodes SET reserved_disk_gb=reserved_disk_gb+growth WHERE id=target.id;
    UPDATE machines SET resources=jsonb_set(resources,'{disk_gb}',to_jsonb(requested)),
        metadata=jsonb_set(metadata,'{resources,disk_gb}',to_jsonb(requested)),
        generation=generation+1,updated_at=clock_timestamp()
    WHERE id=machine_key RETURNING * INTO current;
    INSERT INTO hosted_jobs(id,machine_id,action,request,idempotency_key)
    VALUES(job_key,machine_key,'resize',jsonb_build_object('disk_gb',requested),NULLIF(client_key,''));
    INSERT INTO audit_events(organization_id,actor_id,action,resource_id,request_id,details)
    VALUES(tenant_id,'tenant-api','queue-resize',machine_key,job_key,jsonb_build_object('disk_gb',requested));
    RETURN jsonb_build_object('result','queued','machine',hosted_machine(current));
END;
$$;

INSERT INTO schema_migrations(version) VALUES(8) ON CONFLICT DO NOTHING;
COMMIT;
