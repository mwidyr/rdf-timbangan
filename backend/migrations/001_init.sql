-- 001: foundation. Domain tables (master data, weighing transactions, stock, targets) arrive with
-- their modules, see docs/03-data-model.md.

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    full_name     TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    -- plant_manager = Pengawas, plant_head = SPV (Kepala Pelaksana), weighing_admin = Anggota
    -- (Admin Timbangan), viewer = Pelihat. See docs/02-roles-permissions.md.
    role          TEXT NOT NULL CHECK (role IN ('plant_manager', 'plant_head', 'weighing_admin', 'viewer')),
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Append-only record of every create/update/delete, with old and new values.
CREATE TABLE audit_logs (
    id          BIGSERIAL PRIMARY KEY,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    user_id     BIGINT REFERENCES users(id),
    action      TEXT NOT NULL CHECK (action IN ('create', 'update', 'delete', 'approve', 'reject', 'login', 'export')),
    entity      TEXT NOT NULL,
    entity_id   TEXT,
    old_values  JSONB,
    new_values  JSONB,
    reason      TEXT
);
CREATE INDEX audit_logs_occurred_at_idx ON audit_logs (occurred_at DESC);
CREATE INDEX audit_logs_entity_idx ON audit_logs (entity, entity_id);
