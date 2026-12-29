BEGIN;
SET LOCAL search_path=kw,pg_catalog;

-- Manual imports already retain their original, checksum-verified artifact.
-- Keep the exact bytes of successful automated snapshots for the same audit trail.
ALTER TABLE batches
  ADD COLUMN created_at timestamptz DEFAULT now(),
  ADD COLUMN raw_snapshot bytea CHECK(octet_length(raw_snapshot) <= 8388608);

COMMIT;
