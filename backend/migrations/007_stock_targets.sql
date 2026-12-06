-- 007: opening stock balances and monthly targets (docs/03-data-model.md, "Target dan stok").
-- Stock is entered by hand as an opening balance per storage location and date; what lands in the
-- location afterwards is added by the application (docs/open-questions.md Q2 explains why nothing
-- is subtracted yet). Targets are one row per calendar month; every field is optional so "not set"
-- stays distinguishable from 0.

CREATE TABLE stock_opening_balances (
    id          BIGSERIAL PRIMARY KEY,
    location_id BIGINT NOT NULL REFERENCES locations(id),
    as_of_date  DATE NOT NULL,
    balance_kg  BIGINT NOT NULL CHECK (balance_kg >= 0),
    note        TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 255),
    created_by  BIGINT NOT NULL REFERENCES users(id),
    updated_by  BIGINT NOT NULL REFERENCES users(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (location_id, as_of_date)
);

CREATE TABLE targets (
    month                 DATE PRIMARY KEY CHECK (month = date_trunc('month', month)::date),
    waste_in_kg           BIGINT CHECK (waste_in_kg >= 0),
    rdf_produced_kg       BIGINT CHECK (rdf_produced_kg >= 0),
    rdf_delivered_kg      BIGINT CHECK (rdf_delivered_kg >= 0),
    operating_days        INTEGER CHECK (operating_days BETWEEN 0 AND 31),
    daily_rdf_msw_kg      BIGINT CHECK (daily_rdf_msw_kg >= 0),
    daily_rdf_lfw_kg      BIGINT CHECK (daily_rdf_lfw_kg >= 0),
    daily_trips           INTEGER CHECK (daily_trips >= 0),
    daily_vehicles        INTEGER CHECK (daily_vehicles >= 0),
    efficiency_pct        NUMERIC(5, 2) CHECK (efficiency_pct BETWEEN 0 AND 100),
    updated_by            BIGINT NOT NULL REFERENCES users(id),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);
