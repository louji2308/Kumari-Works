BEGIN;
SET LOCAL search_path=kw,pg_catalog;

-- Scheduled providers for the register feed. Credentials never live here: the bearer token and the
-- database URI come from service configuration. Endpoints carry no query string or userinfo.
CREATE TABLE source_connectors(
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name text NOT NULL UNIQUE CHECK(name ~ '^[a-z0-9][a-z0-9-]{1,62}$'),
  kind text NOT NULL CHECK(kind IN ('https_feed','postgres_view','file_drop')),
  endpoint text CHECK(endpoint IS NULL OR length(endpoint) BETWEEN 1 AND 2048),
  mapping_key text CHECK(mapping_key IS NULL OR mapping_key ~ '^[a-z0-9][a-z0-9-]{1,62}$'),
  interval_minutes int NOT NULL CHECK(interval_minutes BETWEEN 5 AND 10080),
  enabled boolean NOT NULL DEFAULT true,
  next_run_at timestamptz NOT NULL DEFAULT now(),
  last_attempt_at timestamptz,
  last_success_at timestamptz,
  last_error_code text,
  version int NOT NULL DEFAULT 1 CHECK(version>0),
  created_by uuid REFERENCES officers,
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK(kind<>'https_feed' OR endpoint LIKE 'https://%'),
  CHECK(kind<>'postgres_view' OR endpoint IS NULL),
  CHECK(kind<>'file_drop' OR endpoint ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,199}\.(csv|json|xml|xlsx)$')
);
COMMIT;
