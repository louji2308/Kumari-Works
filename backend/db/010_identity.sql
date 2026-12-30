BEGIN;
SET LOCAL search_path=kw,pg_catalog;

ALTER TABLE officers ADD COLUMN synthetic boolean NOT NULL DEFAULT false;
UPDATE officers o SET synthetic=true
WHERE EXISTS (SELECT FROM assignments a WHERE a.officer_id=o.id AND a.order_ref='LOCAL-ONLY');

-- Legacy tokens issued before their origin was recorded cannot safely be classified.
DELETE FROM identities WHERE seeded IS NULL;
ALTER TABLE identities ALTER COLUMN seeded SET NOT NULL;
ALTER TABLE identities ADD COLUMN last_seen_at timestamptz NOT NULL DEFAULT clock_timestamp();
CREATE INDEX identities_assignment ON identities(assignment_id);

CREATE TABLE officer_accounts (
 officer_id uuid PRIMARY KEY REFERENCES officers(id),
 username text NOT NULL UNIQUE CHECK(username ~ '^[a-z0-9._-]{3,64}$'),
 state text NOT NULL CHECK(state IN ('pending','active','suspended')),
 version int NOT NULL DEFAULT 1 CHECK(version > 0)
);

ALTER TABLE assignments ADD CONSTRAINT identity_admin_has_no_jurisdiction CHECK (
 role_code <> 'identity-admin' OR
 (scope='{}'::jsonb AND order_ref='IDENTITY' AND limit_paise IS NULL AND NOT acting)
);
ALTER TABLE assignments ADD CONSTRAINT managed_assignment_role CHECK (
 order_ref <> 'IDENTITY' OR
 (NOT acting AND role_code IN ('identity-admin','acc','ae','aee','bdo','col','data','os','pd','prep','qc','review','vp'))
);
CREATE UNIQUE INDEX single_bootstrap_administrator ON assignments(role_code)
WHERE role_code='identity-admin';
CREATE UNIQUE INDEX one_managed_assignment ON assignments(officer_id)
WHERE order_ref='IDENTITY' AND revoked_at IS NULL;

CREATE TABLE enrollment_invitations (
 code_hash text PRIMARY KEY CHECK(code_hash ~ '^[a-f0-9]{64}$'),
 officer_id uuid NOT NULL REFERENCES officer_accounts(officer_id),
 expires_at timestamptz NOT NULL,
 secret_sealed bytea,
 failures int NOT NULL DEFAULT 0 CHECK(failures BETWEEN 0 AND 6),
 used_at timestamptz,
 CHECK(used_at IS NULL OR secret_sealed IS NULL)
);
CREATE UNIQUE INDEX one_pending_invitation ON enrollment_invitations(officer_id) WHERE used_at IS NULL;

CREATE TABLE authentication_rate (
 bucket text PRIMARY KEY,
 window_start timestamptz NOT NULL,
 hits int NOT NULL CHECK(hits>0)
);

-- Identity administration is separate from the district/operational permission model.
CREATE FUNCTION is_identity_admin() RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS (
  SELECT FROM kw.assignments a
  JOIN kw.officers o ON o.id=a.officer_id
  JOIN kw.officer_accounts c ON c.officer_id=o.id
  WHERE a.id=kw.current_assignment() AND a.role_code='identity-admin'
    AND o.active AND NOT o.synthetic AND c.state='active'
    AND a.revoked_at IS NULL AND a.valid_during @> now()
 )
$$;

REVOKE ALL ON credentials, identities, officer_accounts, enrollment_invitations, authentication_rate FROM PUBLIC;
COMMIT;
