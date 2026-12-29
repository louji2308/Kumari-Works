-- Local client only. Use an encrypted per-account database. Do not cache grants.
CREATE TABLE IF NOT EXISTS cache_state (account TEXT PRIMARY KEY,cursor INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS work_cache(account TEXT,work_id TEXT,body TEXT,dirty INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(account,work_id));
CREATE TABLE IF NOT EXISTS pending_intents(
  request_id TEXT PRIMARY KEY,account TEXT NOT NULL,operation TEXT NOT NULL,
  target TEXT NOT NULL, expected_version INTEGER, body_json TEXT NOT NULL,
  created_at TEXT NOT NULL, retries INTEGER NOT NULL DEFAULT 0,
  state TEXT NOT NULL CHECK(state IN ('pending','sending','conflict','invalid','done'))
);
CREATE TABLE IF NOT EXISTS uploads(account TEXT,artifact_id TEXT,file_ref TEXT,sha256 TEXT,offset INTEGER,PRIMARY KEY(account,artifact_id));
