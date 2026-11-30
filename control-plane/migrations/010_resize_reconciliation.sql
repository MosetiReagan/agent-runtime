BEGIN;

-- resources.disk_gb remains the admitted allocation. Never reduce it on an
-- ambiguous result: the node may have expanded the disk before losing its reply.
ALTER TABLE machines ADD COLUMN disk_confirmed_gb bigint CHECK (disk_confirmed_gb > 0);
ALTER TABLE machines ADD COLUMN disk_resize_state text NOT NULL DEFAULT 'IDLE'
    CHECK (disk_resize_state IN ('IDLE','PENDING','RECONCILIATION_REQUIRED'));
UPDATE machines m SET disk_confirmed_gb=(resources->>'disk_gb')::bigint
WHERE NOT EXISTS (SELECT 1 FROM hosted_jobs j WHERE j.machine_id=m.id AND j.action='resize'
    AND j.state IN ('QUEUED','LEASED','FAILED') AND (j.request->>'disk_gb')::bigint=(m.resources->>'disk_gb')::bigint);
UPDATE machines SET disk_resize_state='RECONCILIATION_REQUIRED'
WHERE disk_confirmed_gb IS NULL AND state<>'DESTROYED';

CREATE OR REPLACE FUNCTION hosted_machine(entry machines) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT jsonb_build_object(
        'id',entry.id,'node_id',entry.node_id,'state',entry.state,'generation',entry.generation,
        'resources',entry.resources,'ports',COALESCE(entry.metadata->'ports','[]'::jsonb),
        'template',entry.metadata->>'template','persistence',COALESCE(entry.metadata->'persistence','false'::jsonb),
        'discard_disk_on_stop',COALESCE(entry.metadata->'discard_disk_on_stop','false'::jsonb),
        'disk',jsonb_build_object('requested_gb',(entry.resources->>'disk_gb')::bigint,
            'reserved_gb',CASE WHEN entry.state='DESTROYED' THEN 0 ELSE (entry.resources->>'disk_gb')::bigint END,
            'confirmed_gb',entry.disk_confirmed_gb,'resize_state',entry.disk_resize_state),
        'created_at',entry.created_at,'updated_at',entry.updated_at);
$$;

ALTER FUNCTION hosted_resize(text,text,text,text,bigint) RENAME TO hosted_resize_v9;
CREATE FUNCTION hosted_resize(tenant_id text,machine_key text,job_key text,client_key text,requested bigint)
RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE outcome jsonb; current machines%ROWTYPE;
BEGIN
    -- Keep the established quota -> machine -> node lock order.
    PERFORM 1 FROM quotas WHERE organization_id=tenant_id FOR UPDATE;
    SELECT * INTO current FROM machines WHERE id=machine_key AND organization_id=tenant_id FOR UPDATE;
    IF FOUND AND current.disk_resize_state<>'IDLE' AND requested<>(current.resources->>'disk_gb')::bigint THEN
        RETURN jsonb_build_object('result','conflict');
    END IF;
    outcome := hosted_resize_v9(tenant_id,machine_key,job_key,client_key,requested);
    IF outcome->>'result'='queued' THEN
        UPDATE machines SET disk_resize_state='PENDING' WHERE id=machine_key RETURNING * INTO current;
        outcome := jsonb_build_object('result','queued','machine',hosted_machine(current));
    END IF;
    RETURN outcome;
END;
$$;

ALTER FUNCTION hosted_complete(text,text,text,text,text,bigint) RENAME TO hosted_complete_v9;
CREATE FUNCTION hosted_complete(node_key text,node_digest text,job_key text,lease_key text,result_state text,
    local_generation bigint,confirmed_disk bigint,resize_pending boolean)
RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE current machines%ROWTYPE; job hosted_jobs%ROWTYPE; outcome jsonb; confirmed boolean;
BEGIN
    IF NOT EXISTS(SELECT 1 FROM nodes WHERE id=node_key AND enabled AND token_sha256=node_digest) THEN
        RETURN jsonb_build_object('result','unauthorized');
    END IF;
    SELECT m.* INTO current FROM machines m JOIN hosted_jobs j ON j.machine_id=m.id
        WHERE j.id=job_key AND m.node_id=node_key FOR UPDATE OF m;
    IF NOT FOUND THEN RETURN jsonb_build_object('result','stale'); END IF;
    SELECT * INTO job FROM hosted_jobs WHERE id=job_key FOR UPDATE;
    IF job.lease_id IS DISTINCT FROM lease_key THEN RETURN jsonb_build_object('result','stale'); END IF;
    IF job.action<>'resize' THEN
        outcome := hosted_complete_v9(node_key,node_digest,job_key,lease_key,result_state,local_generation);
        IF outcome->>'result'='recorded' AND result_state IN ('RUNNING','STOPPED') AND current.disk_resize_state='IDLE' THEN
            UPDATE machines SET disk_confirmed_gb=(resources->>'disk_gb')::bigint WHERE id=current.id;
        END IF;
        RETURN outcome;
    END IF;
    IF job.state IN ('DONE','FAILED') THEN RETURN jsonb_build_object('result','recorded'); END IF;
    IF job.state<>'LEASED' OR result_state NOT IN ('RUNNING','STOPPED','FAILED') THEN
        RETURN jsonb_build_object('result','invalid');
    END IF;
    confirmed := result_state IN ('RUNNING','STOPPED') AND NOT COALESCE(resize_pending,true)
        AND confirmed_disk=(current.resources->>'disk_gb')::bigint
        AND local_generation>=current.node_generation;
    UPDATE hosted_jobs SET state=CASE WHEN confirmed THEN 'DONE' ELSE 'FAILED' END,
        completed_at=clock_timestamp() WHERE id=job_key;
    UPDATE machines SET state=CASE WHEN confirmed THEN result_state ELSE state END,
        disk_confirmed_gb=CASE WHEN confirmed THEN confirmed_disk ELSE disk_confirmed_gb END,
        disk_resize_state=CASE WHEN confirmed THEN 'IDLE' ELSE 'RECONCILIATION_REQUIRED' END,
        generation=greatest(generation+1,local_generation),node_generation=greatest(node_generation,local_generation),
        updated_at=clock_timestamp() WHERE id=current.id;
    INSERT INTO audit_events(organization_id,actor_id,action,resource_id,request_id,details)
    VALUES(current.organization_id,node_key,'complete-resize',current.id,job_key,
        jsonb_build_object('confirmed',COALESCE(confirmed,false),'reserved_gb',(current.resources->>'disk_gb')::bigint));
    RETURN jsonb_build_object('result','recorded');
END;
$$;

-- An older node cannot supply disk confirmation. Its result remains unknown
-- until a current node's authenticated observation or retry confirms expansion.
CREATE FUNCTION hosted_complete(text,text,text,text,text,bigint) RETURNS jsonb LANGUAGE sql AS $$
    SELECT hosted_complete($1,$2,$3,$4,$5,$6,NULL,true);
$$;

ALTER FUNCTION hosted_observe(text,text,jsonb) RENAME TO hosted_observe_v9;
CREATE FUNCTION hosted_observe(node_key text,node_digest text,report jsonb)
RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE observed record; accepted boolean;
BEGIN
    accepted := hosted_observe_v9(node_key,node_digest,report);
    IF NOT accepted THEN RETURN false; END IF;
    FOR observed IN SELECT * FROM jsonb_to_recordset(report)
        AS item(machine_id text,generation bigint,state text,disk_confirmed_gb bigint,disk_resize_pending boolean)
        ORDER BY item.machine_id
    LOOP
        UPDATE machines m SET disk_confirmed_gb=observed.disk_confirmed_gb,disk_resize_state='IDLE'
        WHERE m.id=observed.machine_id AND m.node_id=node_key AND m.state IN ('RUNNING','STOPPED')
            AND observed.state=m.state AND observed.generation>=m.node_generation
            AND observed.disk_resize_pending=false AND observed.disk_confirmed_gb=(m.resources->>'disk_gb')::bigint
            AND NOT EXISTS(SELECT 1 FROM hosted_jobs j WHERE j.machine_id=m.id AND j.state IN ('QUEUED','LEASED'));
    END LOOP;
    RETURN true;
END;
$$;

INSERT INTO schema_migrations(version) VALUES(10);
COMMIT;
