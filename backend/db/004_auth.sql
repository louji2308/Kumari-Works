BEGIN;
SET LOCAL search_path=kw,pg_catalog;
-- Sign-in credentials. The password is an Argon2id hash. The TOTP secret is sealed with
-- AES-256-GCM using a key from KW_SECRET_KEY, so a database dump alone does not reveal it.
-- last_step prevents replay of an authenticator code within its validity window.
CREATE TABLE credentials(
 officer_id uuid PRIMARY KEY REFERENCES officers,
 username text NOT NULL UNIQUE CHECK(username ~ '^[a-z0-9._-]{3,64}$'),
 password_hash text NOT NULL,
 totp_sealed bytea NOT NULL,
 permissions text[] NOT NULL,
 last_step bigint NOT NULL DEFAULT -1,
 failures int NOT NULL DEFAULT 0 CHECK(failures>=0),
 locked_until timestamptz,
 updated_at timestamptz NOT NULL DEFAULT now()
);
COMMIT;
