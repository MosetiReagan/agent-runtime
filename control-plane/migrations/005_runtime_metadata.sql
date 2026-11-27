BEGIN;

CREATE TABLE IF NOT EXISTS schema_migrations(version bigint PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS runtime_namespaces (
    namespace text PRIMARY KEY,
    owner text NOT NULL
);
CREATE TABLE IF NOT EXISTS runtime_machine_records (
    namespace text NOT NULL REFERENCES runtime_namespaces(namespace),
    machine_id text NOT NULL,
    tenant text NOT NULL,
    generation bigint NOT NULL CHECK (generation > 0),
    record jsonb NOT NULL,
    PRIMARY KEY(namespace,machine_id)
);
CREATE INDEX IF NOT EXISTS runtime_machines_by_tenant ON runtime_machine_records(namespace,tenant,machine_id);
CREATE TABLE IF NOT EXISTS runtime_operation_records (
    namespace text NOT NULL,
    machine_id text NOT NULL,
    key_hash char(64) NOT NULL,
    updated_at timestamptz NOT NULL,
    record jsonb NOT NULL,
    PRIMARY KEY(namespace,machine_id,key_hash),
    FOREIGN KEY(namespace,machine_id) REFERENCES runtime_machine_records(namespace,machine_id)
);
CREATE INDEX IF NOT EXISTS runtime_operation_history ON runtime_operation_records(namespace,machine_id,updated_at DESC);

INSERT INTO schema_migrations(version) VALUES(5) ON CONFLICT DO NOTHING;
COMMIT;
