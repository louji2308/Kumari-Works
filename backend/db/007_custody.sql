BEGIN;
SET LOCAL search_path=kw,pg_catalog;

-- The destination of a handoff must have the same access to this work as
-- they would need to read it after accepting custody.
CREATE FUNCTION assignment_visible_work(w uuid, subject_assignment uuid)
RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS (
  SELECT 1 FROM works x
  JOIN assignments a ON a.id = subject_assignment
  JOIN officers o ON o.id = a.officer_id AND o.active
  WHERE x.id = w AND a.revoked_at IS NULL AND a.valid_during @> now()
    AND (
      coalesce((a.scope->>'district')::boolean, false)
      OR ((a.scope ? 'blockIds' OR a.scope ? 'schemes')
          AND (NOT (a.scope ? 'blockIds') OR a.scope->'blockIds' ? x.block_id::text)
          AND (NOT (a.scope ? 'schemes') OR a.scope->'schemes' ? x.scheme))
    )
 ) $$;

CREATE OR REPLACE FUNCTION visible_work(w uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT kw.assignment_visible_work(w, kw.current_assignment()) $$;
COMMIT;
