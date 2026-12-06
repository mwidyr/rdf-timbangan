-- 005: weighbridge transactions (docs/03-data-model.md). Two tables because the client's template
-- has two sheets: Penerimaan (receipts) and Hasil Produksi & Pengiriman (outputs; a row is a
-- delivery when its location is an offtaker). net_kg, duration_min, shift and tx_date are derived by
-- the server from the entered times and weights; they are stored so reports stay fast and stable.

CREATE TABLE receipts (
    id                  BIGSERIAL PRIMARY KEY,
    tx_date             DATE NOT NULL,
    shift               SMALLINT NOT NULL CHECK (shift BETWEEN 1 AND 3),
    category_id         BIGINT NOT NULL REFERENCES receipt_categories(id),
    vehicle_type_id     BIGINT REFERENCES vehicle_types(id),
    plate_no            TEXT NOT NULL CHECK (plate_no <> ''),
    door_no             TEXT NOT NULL DEFAULT '',
    region_id           BIGINT REFERENCES regions(id),
    origin_id           BIGINT REFERENCES origins(id),
    time_in             TIMESTAMPTZ NOT NULL,
    time_out            TIMESTAMPTZ NOT NULL,
    duration_min        INTEGER NOT NULL CHECK (duration_min >= 0),
    weight_in_kg        INTEGER NOT NULL CHECK (weight_in_kg >= 0),
    weight_out_kg       INTEGER NOT NULL CHECK (weight_out_kg >= 0),
    net_kg              INTEGER NOT NULL CHECK (net_kg >= 0),
    note                TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 255),
    location_id         BIGINT REFERENCES locations(id),
    operator_in         TEXT NOT NULL DEFAULT '',
    operator_out        TEXT NOT NULL DEFAULT '',
    verification_status TEXT NOT NULL DEFAULT 'belum_diverifikasi'
                        CHECK (verification_status IN ('belum_diverifikasi', 'benar', 'beda')),
    created_by          BIGINT NOT NULL REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (time_out >= time_in)
);
CREATE INDEX receipts_date_shift_idx ON receipts (tx_date, shift);
CREATE INDEX receipts_time_in_idx ON receipts (time_in DESC);
CREATE INDEX receipts_category_idx ON receipts (category_id);
CREATE INDEX receipts_origin_idx ON receipts (origin_id);

CREATE TABLE outputs (
    id                  BIGSERIAL PRIMARY KEY,
    tx_date             DATE NOT NULL,
    shift               SMALLINT NOT NULL CHECK (shift BETWEEN 1 AND 3),
    category_id         BIGINT NOT NULL REFERENCES output_categories(id),
    plate_no            TEXT NOT NULL CHECK (plate_no <> ''),
    driver_id           BIGINT REFERENCES drivers(id),
    location_id         BIGINT NOT NULL REFERENCES locations(id),
    line_id             BIGINT REFERENCES production_lines(id),
    time_in             TIMESTAMPTZ NOT NULL,
    time_out            TIMESTAMPTZ NOT NULL,
    duration_min        INTEGER NOT NULL CHECK (duration_min >= 0),
    weight_in_kg        INTEGER NOT NULL CHECK (weight_in_kg >= 0),
    weight_out_kg       INTEGER NOT NULL CHECK (weight_out_kg >= 0),
    net_kg              INTEGER NOT NULL CHECK (net_kg >= 0),
    receipt_no          TEXT NOT NULL DEFAULT '',
    shipper_name        TEXT NOT NULL DEFAULT '',
    note                TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 255),
    operator_in         TEXT NOT NULL DEFAULT '',
    operator_out        TEXT NOT NULL DEFAULT '',
    verification_status TEXT NOT NULL DEFAULT 'belum_diverifikasi'
                        CHECK (verification_status IN ('belum_diverifikasi', 'benar', 'beda')),
    created_by          BIGINT NOT NULL REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (time_out >= time_in)
);
CREATE INDEX outputs_date_shift_idx ON outputs (tx_date, shift);
CREATE INDEX outputs_time_in_idx ON outputs (time_in DESC);
CREATE INDEX outputs_category_idx ON outputs (category_id);
CREATE INDEX outputs_location_idx ON outputs (location_id);
