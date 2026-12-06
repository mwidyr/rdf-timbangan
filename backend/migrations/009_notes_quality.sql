-- 009: daily notes and quality trend (docs/12-perubahan-masukan-client-des-2026.md, sections 5 and 7).
-- Both are entered by Pengawas and SPV on the dashboard. plant is 'msw' or 'lfw'; a note without a
-- plant applies to the whole facility. The quality score scale (0.0-10.0) is a recommendation, not
-- a client rule (open question Q18).

CREATE TABLE daily_notes (
    id         BIGSERIAL PRIMARY KEY,
    note_date  DATE NOT NULL,
    plant      TEXT CHECK (plant IN ('msw', 'lfw')),
    body       TEXT NOT NULL CHECK (btrim(body) <> '' AND char_length(body) <= 255),
    created_by BIGINT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX daily_notes_date_idx ON daily_notes (note_date DESC, id DESC);

CREATE TABLE quality_trends (
    tx_date    DATE NOT NULL,
    plant      TEXT NOT NULL CHECK (plant IN ('msw', 'lfw')),
    score      NUMERIC(3, 1) NOT NULL CHECK (score BETWEEN 0 AND 10),
    created_by BIGINT NOT NULL REFERENCES users(id),
    updated_by BIGINT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tx_date, plant)
);
