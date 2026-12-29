BEGIN;
SET LOCAL search_path=kw,pg_catalog;
-- Local verification overlay. Each row is one officer's check of one measurement, bound to the scope
-- fingerprint, unit, quantity and evidence it was made against. Rows are append-only. Imports and the
-- register never write here, so a source revision cannot overwrite verification history.
CREATE TABLE verifications(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 seq bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 measurement_id uuid NOT NULL REFERENCES measurements,
 work_id uuid NOT NULL REFERENCES works,
 source_record_id uuid REFERENCES source_records,
 scope_fingerprint text NOT NULL,
 unit text NOT NULL,
 verified_qty numeric NOT NULL CHECK(verified_qty>=0),
 decision text NOT NULL CHECK(decision IN ('verified','rejected')),
 evidence_ids uuid[] NOT NULL DEFAULT '{}',
 evidence_digest text NOT NULL,
 officer_id uuid NOT NULL REFERENCES officers,
 reason text NOT NULL DEFAULT '',
 checked_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX verifications_by_work ON verifications(work_id, measurement_id, seq);
CREATE TRIGGER protect_verifications BEFORE UPDATE OR DELETE ON verifications FOR EACH ROW EXECUTE FUNCTION keep_event();
CREATE TRIGGER protect_verifications_truncate BEFORE TRUNCATE ON verifications FOR EACH STATEMENT EXECUTE FUNCTION keep_event();
COMMIT;
