-- 006: Excel import (docs/06-excel-import.md). An upload becomes a batch in status 'preview' with one
-- row per spreadsheet row (raw values kept as read). Confirming validates again against the current
-- master data and the admin's value mapping, then writes the valid rows in one transaction.

CREATE TABLE import_batches (
    id             BIGSERIAL PRIMARY KEY,
    kind           TEXT NOT NULL CHECK (kind IN ('receipts', 'outputs')),
    filename       TEXT NOT NULL,
    file_hash      TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'preview' CHECK (status IN ('preview', 'imported', 'cancelled')),
    total_rows     INTEGER NOT NULL DEFAULT 0,
    imported_rows  INTEGER NOT NULL DEFAULT 0,
    skipped_rows   INTEGER NOT NULL DEFAULT 0,
    created_by     BIGINT NOT NULL REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    confirmed_at   TIMESTAMPTZ
);
CREATE INDEX import_batches_hash_idx ON import_batches (file_hash, kind);

CREATE TABLE import_rows (
    batch_id BIGINT NOT NULL REFERENCES import_batches(id) ON DELETE CASCADE,
    row_no   INTEGER NOT NULL,       -- the row number in the spreadsheet, as the user sees it
    raw      JSONB NOT NULL,         -- header name -> cell text/number as read
    PRIMARY KEY (batch_id, row_no)
);

ALTER TABLE receipts ADD COLUMN import_batch_id BIGINT REFERENCES import_batches(id);
ALTER TABLE outputs  ADD COLUMN import_batch_id BIGINT REFERENCES import_batches(id);
CREATE INDEX receipts_import_batch_idx ON receipts (import_batch_id) WHERE import_batch_id IS NOT NULL;
CREATE INDEX outputs_import_batch_idx  ON outputs  (import_batch_id) WHERE import_batch_id IS NOT NULL;
