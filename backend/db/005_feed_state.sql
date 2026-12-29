BEGIN;
SET LOCAL search_path=kw,pg_catalog;
-- Feed degradation. A failed fetch sets status 'degraded' and keeps the last-known-good snapshots.
-- freshness_hours is the watermark limit after which current eligibility is suppressed (default 48, configurable).
ALTER TABLE sources ADD COLUMN last_error_code text, ADD COLUMN last_error_at timestamptz, ADD COLUMN degraded_since timestamptz;
ALTER TABLE runtime ADD COLUMN freshness_hours int NOT NULL DEFAULT 48 CHECK(freshness_hours BETWEEN 1 AND 168);
COMMIT;
