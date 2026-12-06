-- 011: marks drivers of internal production vehicles, for the driver KPI (client feedback 25 Nov
-- 2026: the KPI is only for internal production vehicles, by trips, with the driver's name).
-- Existing drivers default to external; admins mark the internal ones in Master Data.

ALTER TABLE drivers ADD COLUMN is_internal BOOLEAN NOT NULL DEFAULT false;
