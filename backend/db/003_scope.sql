BEGIN;
SET LOCAL search_path=kw,pg_catalog;
-- Work-level authorisation. The API sets kw.assignment for each authenticated transaction.
-- An assignment sees every work only when its scope has district=true. Otherwise it sees works that
-- match blockIds and/or schemes (at least one of them must be present). Missing or empty scope sees nothing.
CREATE FUNCTION current_assignment() RETURNS uuid LANGUAGE sql STABLE AS $$
 SELECT nullif(current_setting('kw.assignment', true), '')::uuid $$;
CREATE FUNCTION is_district() RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT coalesce((SELECT (a.scope->>'district')::boolean FROM assignments a WHERE a.id = current_assignment()), false) $$;
CREATE FUNCTION visible_work(w uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS (
  SELECT 1 FROM works x, assignments a
  WHERE x.id = w AND a.id = current_assignment()
    AND a.revoked_at IS NULL AND a.valid_during @> now()
    AND (
      coalesce((a.scope->>'district')::boolean, false)
      OR ((a.scope ? 'blockIds' OR a.scope ? 'schemes')
          AND (NOT (a.scope ? 'blockIds') OR x.block_id::text IN (SELECT jsonb_array_elements_text(a.scope->'blockIds')))
          AND (NOT (a.scope ? 'schemes') OR x.scheme IN (SELECT jsonb_array_elements_text(a.scope->'schemes'))))
    )
 ) $$;
-- Seeded local identities keep district reach. They were created with scope '{}' before this release.
UPDATE assignments SET scope = scope || '{"district": true}'::jsonb WHERE order_ref = 'LOCAL-ONLY';
COMMIT;
