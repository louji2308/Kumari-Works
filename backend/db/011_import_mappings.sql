BEGIN;
SET LOCAL search_path=kw,pg_catalog;

-- Administrator-owned input profiles (the Source Configuration and Field Mapping stages).
-- A profile maps a provider's column names and units onto the canonical kw.csv.v1 register.
-- Canonical validation stays strict and runs after the mapping. Published versions are immutable;
-- a correction is a new draft version that a different officer reviews.
CREATE TABLE import_mappings(
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  mapping_key text NOT NULL CHECK(mapping_key ~ '^[a-z0-9][a-z0-9-]{1,62}$'),
  profile_version int NOT NULL CHECK(profile_version>0),
  state text NOT NULL CHECK(state IN ('draft','published','rejected','retired')),
  spec jsonb NOT NULL CHECK(jsonb_typeof(spec)='object'),
  author uuid NOT NULL REFERENCES officers,
  reviewer uuid REFERENCES officers,
  created_at timestamptz NOT NULL DEFAULT now(),
  version int NOT NULL DEFAULT 1,
  CHECK(author<>reviewer),
  CHECK(state<>'published' OR reviewer IS NOT NULL),
  UNIQUE(mapping_key,profile_version)
);
-- At most one published version per key.
CREATE UNIQUE INDEX one_published_mapping ON import_mappings(mapping_key) WHERE state='published';

-- Each staged batch remembers the reviewed profile it was read with. Publication re-reads the same bytes
-- with the same profile, so the reviewed preview and the published register cannot diverge.
ALTER TABLE batches ADD COLUMN mapping_id uuid REFERENCES import_mappings;
COMMIT;
