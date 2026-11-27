BEGIN;

ALTER TABLE users ADD COLUMN IF NOT EXISTS disabled_at timestamptz;
ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS user_id text REFERENCES users(id);
CREATE INDEX IF NOT EXISTS api_keys_tenant_members ON api_keys(organization_id,user_id);

ALTER TABLE billing_outbox ADD COLUMN IF NOT EXISTS lease_id text;
ALTER TABLE billing_outbox ADD COLUMN IF NOT EXISTS lease_until timestamptz;
ALTER TABLE billing_outbox ADD COLUMN IF NOT EXISTS available_at timestamptz NOT NULL DEFAULT now();
CREATE INDEX IF NOT EXISTS billing_ready ON billing_outbox(available_at,id) WHERE delivered_at IS NULL;

CREATE TABLE IF NOT EXISTS billing_tariffs (
    organization_id text NOT NULL REFERENCES organizations(id),
    effective_at timestamptz NOT NULL,
    currency char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    cpu_hour_micros bigint NOT NULL CHECK (cpu_hour_micros >= 0),
    memory_gib_hour_micros bigint NOT NULL CHECK (memory_gib_hour_micros >= 0),
    PRIMARY KEY (organization_id,effective_at)
);

INSERT INTO schema_migrations(version) VALUES(4) ON CONFLICT DO NOTHING;
COMMIT;
