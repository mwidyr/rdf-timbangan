-- 010: which plant a category belongs to, for the MSW / LFW / Gabungan dashboard filter
-- (docs/12-perubahan-masukan-client-des-2026.md, section 6). 'umum' means "not clearly MSW or LFW":
-- such rows only show under Gabungan. The initial mapping below is a recommendation awaiting the
-- client (open question Q19); admins can change it in Master Data.

ALTER TABLE receipt_categories ADD COLUMN plant TEXT NOT NULL DEFAULT 'umum' CHECK (plant IN ('msw', 'lfw', 'umum'));
ALTER TABLE output_categories  ADD COLUMN plant TEXT NOT NULL DEFAULT 'umum' CHECK (plant IN ('msw', 'lfw', 'umum'));

UPDATE receipt_categories SET plant = 'msw' WHERE name IN ('Fresh Waste', 'TPS 3R');

UPDATE output_categories SET plant = 'lfw' WHERE name IN (
  'RDF LFW', 'LFW COARSE', 'BAHAN BAKU LFW', 'RESIDU LFW (INCOMBUST)', 'RESIDU LFW to ZONA LANDFILL',
  'LFW DUAL PROSES', 'RESIDU HUMUSOIL');
UPDATE output_categories SET plant = 'msw' WHERE name IN (
  'RDF MSW', 'FINE MSW', 'RESIDU MSW (INCOMBUST)', 'RESIDU MSW to ZONA LANDFILL', 'MANUAL SORTING',
  'SUN DRY BAY', 'MSW DUAL PROSES');
