BEGIN;
SET LOCAL search_path=kw,pg_catalog;
-- NULL denotes a legacy credential whose issuance type was not recorded.
-- The first rotation revokes all such credentials for the selected assignment.
ALTER TABLE identities ADD COLUMN seeded boolean;
ALTER TABLE identities ALTER COLUMN seeded SET DEFAULT false;
CREATE UNIQUE INDEX seeded_identity ON identities(assignment_id) WHERE seeded;
COMMIT;
