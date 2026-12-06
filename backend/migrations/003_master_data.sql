-- 003: master data (docs/03-data-model.md). Admins add and rename rows through the UI; rows are never
-- deleted, only deactivated, so old transactions keep their references. Names are unique ignoring
-- case, and stored trimmed with single spaces so "TAMAN SARI" and "taman  sari " cannot coexist.

CREATE TABLE regions (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (name <> '' AND name = btrim(name) AND name !~ '  '),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX regions_name_lower_idx ON regions (lower(name));

CREATE TABLE origins (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (name <> '' AND name = btrim(name) AND name !~ '  '),
    region_id BIGINT REFERENCES regions(id),
    kind TEXT NOT NULL DEFAULT 'kecamatan' CHECK (kind IN ('kecamatan', 'tps3r', 'facility', 'blacklist')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX origins_name_lower_idx ON origins (lower(name));

CREATE TABLE receipt_categories (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (name <> '' AND name = btrim(name) AND name !~ '  '),
    counts_as_waste_in BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX receipt_categories_name_lower_idx ON receipt_categories (lower(name));

CREATE TABLE output_categories (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (name <> '' AND name = btrim(name) AND name !~ '  '),
    flow TEXT NOT NULL DEFAULT 'production' CHECK (flow IN ('production', 'residue', 'dual_process', 'movement')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX output_categories_name_lower_idx ON output_categories (lower(name));

CREATE TABLE vehicle_types (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (name <> '' AND name = btrim(name) AND name !~ '  '),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX vehicle_types_name_lower_idx ON vehicle_types (lower(name));

CREATE TABLE drivers (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (name <> '' AND name = btrim(name) AND name !~ '  '),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX drivers_name_lower_idx ON drivers (lower(name));

CREATE TABLE production_lines (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (name <> '' AND name = btrim(name) AND name !~ '  '),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX production_lines_name_lower_idx ON production_lines (lower(name));

CREATE TABLE locations (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (name <> '' AND name = btrim(name) AND name !~ '  '),
    is_storage BOOLEAN NOT NULL DEFAULT FALSE,
    is_offtaker BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX locations_name_lower_idx ON locations (lower(name));

CREATE INDEX origins_region_idx ON origins (region_id);
