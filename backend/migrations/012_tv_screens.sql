-- 012: videotron / LED screens (docs/05-dashboard-spec.md section 4, docs/12 section 8). A screen
-- opens without login at /tv/{slug}?token=...; the token only unlocks one read-only summary
-- endpoint and never starts a session. Pengawas can rotate a token from Pengaturan.
-- 'kontrol' (LED in the control room, combined plants) is an assumption (open question Q21).

CREATE TABLE tv_screens (
    slug       TEXT PRIMARY KEY CHECK (slug IN ('lama', 'baru', 'kontrol')),
    name       TEXT NOT NULL,
    plant      TEXT NOT NULL CHECK (plant IN ('msw', 'lfw', 'gabungan')),
    token      TEXT NOT NULL UNIQUE,
    rotated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO tv_screens (slug, name, plant, token) VALUES
  ('lama', 'Hanggar Sampah Lama (LFW)', 'lfw', replace(gen_random_uuid()::text, '-', '') || replace(gen_random_uuid()::text, '-', '')),
  ('baru', 'Hanggar Sampah Baru (MSW)', 'msw', replace(gen_random_uuid()::text, '-', '') || replace(gen_random_uuid()::text, '-', '')),
  ('kontrol', 'LED Control Room (Gabungan)', 'gabungan', replace(gen_random_uuid()::text, '-', '') || replace(gen_random_uuid()::text, '-', ''));
