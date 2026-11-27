BEGIN;

CREATE INDEX IF NOT EXISTS machines_tenant_cursor ON machines(organization_id, id COLLATE "C");
CREATE INDEX IF NOT EXISTS runtime_machines_tenant_cursor ON runtime_machine_records(namespace, tenant, machine_id COLLATE "C");

CREATE OR REPLACE FUNCTION hosted_machine(entry machines) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT jsonb_build_object(
        'id', entry.id, 'node_id', entry.node_id, 'state', entry.state,
        'generation', entry.generation, 'resources', entry.resources, 'ports', COALESCE(entry.metadata->'ports','[]'::jsonb),
        'template', entry.metadata->>'template',
        'persistence', COALESCE(entry.metadata->'persistence','false'::jsonb),
        'discard_disk_on_stop', COALESCE(entry.metadata->'discard_disk_on_stop','false'::jsonb),
        'created_at', entry.created_at, 'updated_at', entry.updated_at);
$$;

INSERT INTO schema_migrations(version) VALUES (9) ON CONFLICT DO NOTHING;

COMMIT;
