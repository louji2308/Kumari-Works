BEGIN;
SET LOCAL search_path=kw,pg_catalog;
CREATE TABLE runtime(singleton bool PRIMARY KEY DEFAULT true CHECK(singleton),mode text NOT NULL,offset_days int NOT NULL DEFAULT 0);
CREATE TABLE identities(token_hash text PRIMARY KEY, assignment_id uuid NOT NULL REFERENCES assignments, permissions text[] NOT NULL, expires_at timestamptz NOT NULL);
CREATE TABLE devices(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),officer_id uuid NOT NULL REFERENCES officers,installation text NOT NULL,token text,updated_at timestamptz DEFAULT now(), UNIQUE(officer_id,installation));
CREATE TABLE changes(seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,work_id uuid REFERENCES works,kind text NOT NULL,entity_id uuid NOT NULL,at_time timestamptz NOT NULL DEFAULT now());
ALTER TABLE audit ADD COLUMN work_id uuid REFERENCES works, ADD COLUMN claim_id uuid REFERENCES claims;
ALTER TABLE claims ADD COLUMN work_id uuid REFERENCES works, ADD COLUMN creator uuid REFERENCES officers,ADD COLUMN origin text NOT NULL DEFAULT 'local';
ALTER TABLE obligations ADD COLUMN summary text NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN action text NOT NULL DEFAULT 'Review',ADD COLUMN local_task bool NOT NULL DEFAULT false;
ALTER TABLE decisions ADD COLUMN current bool NOT NULL DEFAULT true;
ALTER TABLE decisions DROP CONSTRAINT decisions_work_id_scope_key_input_hash_key;
CREATE UNIQUE INDEX current_decision ON decisions(work_id,scope_key) WHERE current;
ALTER TABLE evidence ADD COLUMN creator uuid REFERENCES officers,ADD COLUMN revision int NOT NULL DEFAULT 1;
ALTER TABLE artifacts ADD COLUMN content bytea NOT NULL DEFAULT ''::bytea;
ALTER TABLE batches ADD COLUMN summary jsonb NOT NULL DEFAULT '{}';
CREATE TABLE source_snapshots(work_id uuid PRIMARY KEY REFERENCES works, row_data jsonb NOT NULL,source_id uuid REFERENCES sources, updated_at timestamptz NOT NULL);
CREATE INDEX open_tasks ON tasks(obligation_id,stage) WHERE exited_at IS NULL;
CREATE INDEX obligations_by_work ON obligations(work_id);
CREATE INDEX claim_work ON claims(work_id);
CREATE INDEX audit_work ON audit(work_id,at_time);
CREATE INDEX work_items ON items(work_id);
CREATE INDEX lot_item ON lots(item_id);
CREATE INDEX event_matches ON matches(event_id);
CREATE INDEX evidence_work ON evidence(work_id);
CREATE VIEW task_api AS SELECT t.*,o.work_id,a.role_code,a.officer_id FROM tasks t JOIN obligations o ON o.id=t.obligation_id LEFT JOIN assignments a ON a.id=t.owner;
CREATE VIEW money_api AS
 SELECT s.id,s.version,s.claim_id,c.work_id,s.net,b.confirmed_net,
 COALESCE((SELECT SUM(m.amount) FROM matches m JOIN ledger l ON l.id=m.event_id WHERE m.settlement_id=s.id AND l.kind='reversal'),0) reversed,s.disputed
 FROM settlements s JOIN balances b USING(id) JOIN claims c ON c.id=s.claim_id;
COMMIT;
