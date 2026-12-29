-- Single district, single environment per database. Fresh schema only.
-- Starting migration for the design. Own this schema with a separate migration role.
BEGIN;
CREATE SCHEMA kw;
SET LOCAL search_path = kw, pg_catalog;
CREATE DOMAIN paise AS bigint CHECK (VALUE BETWEEN 0 AND 9007199254740991);
CREATE DOMAIN qty AS numeric(18,6) CHECK (VALUE >= 0 AND VALUE <> 'NaN'::numeric);
CREATE TABLE officers(id uuid PRIMARY KEY DEFAULT gen_random_uuid(), subject text UNIQUE NOT NULL, display_name text NOT NULL, active boolean NOT NULL DEFAULT true);
CREATE TABLE blocks(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),code text UNIQUE NOT NULL,labels jsonb NOT NULL);
CREATE TABLE assignments(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),officer_id uuid NOT NULL REFERENCES officers,role_code text NOT NULL,valid_during tstzrange NOT NULL CHECK(NOT isempty(valid_during)),order_ref text NOT NULL,scope jsonb NOT NULL,limit_paise paise,acting boolean NOT NULL DEFAULT false,revoked_at timestamptz,version int NOT NULL DEFAULT 1);
CREATE INDEX who ON assignments(officer_id,role_code) WHERE revoked_at IS NULL;
CREATE TABLE sources(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),code text NOT NULL UNIQUE,kind text NOT NULL,config_ref text NOT NULL,cursor_token text,complete_through timestamptz,last_success timestamptz,status text NOT NULL);
CREATE TABLE artifacts(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),uploader uuid REFERENCES officers,object_key text NOT NULL UNIQUE,sha256 text NOT NULL CHECK(sha256 ~ '^[a-f0-9]{64}$'),state text NOT NULL,metadata jsonb NOT NULL,expires_at timestamptz,version int NOT NULL DEFAULT 1);
CREATE TABLE batches(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),source_id uuid NOT NULL REFERENCES sources,artifact_id uuid REFERENCES artifacts,checksum text NOT NULL,state text NOT NULL,issues jsonb NOT NULL DEFAULT '[]',version int NOT NULL DEFAULT 1,UNIQUE(source_id,checksum));
CREATE TABLE source_records(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),source_id uuid NOT NULL REFERENCES sources,batch_id uuid NOT NULL REFERENCES batches,kind text NOT NULL,external_key text NOT NULL,revision text NOT NULL,effective_at timestamptz NOT NULL,observed_at timestamptz NOT NULL DEFAULT now(),digest text NOT NULL,payload jsonb NOT NULL,UNIQUE(source_id,kind,external_key,revision));
CREATE TABLE calendars(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),order_ref text NOT NULL,schedule jsonb NOT NULL, version int NOT NULL DEFAULT 1);
CREATE TABLE rule_versions(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),rule_key text NOT NULL,version int NOT NULL,spec jsonb NOT NULL,source_doc uuid NOT NULL REFERENCES artifacts,author uuid NOT NULL REFERENCES officers,reviewer uuid REFERENCES officers,state text NOT NULL CHECK(state IN ('draft','published','rejected','retired')),valid_during daterange NOT NULL,CHECK(author<>reviewer),CHECK(state<>'published' OR reviewer IS NOT NULL),UNIQUE(rule_key,version));
CREATE TABLE packages(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),reference text NOT NULL UNIQUE,billing text NOT NULL CHECK(billing IN ('independent','joint','unknown')));
CREATE TABLE works(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),code text UNIQUE NOT NULL,block_id uuid NOT NULL REFERENCES blocks,package_id uuid REFERENCES packages,scheme text NOT NULL,labels jsonb NOT NULL,estimate paise NOT NULL,progress_bps int CHECK(progress_bps BETWEEN 0 AND 10000),physical_state text NOT NULL,contract_state text NOT NULL,source_record uuid REFERENCES source_records,version int NOT NULL DEFAULT 1);
CREATE INDEX register ON works(block_id,scheme,code);
CREATE TABLE conflicts(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),work_id uuid REFERENCES works,field_key text NOT NULL,refs jsonb NOT NULL,resolution jsonb,version int NOT NULL DEFAULT 1);
CREATE TABLE agreements(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),reference text NOT NULL,version int NOT NULL,valid_during daterange NOT NULL,basis text NOT NULL,rule_id uuid REFERENCES rule_versions,terms jsonb NOT NULL,UNIQUE(reference,version));
CREATE TABLE items(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),work_id uuid NOT NULL REFERENCES works,agreement_id uuid NOT NULL REFERENCES agreements,item_key text NOT NULL,unit text NOT NULL,approved_qty qty NOT NULL,rate paise NOT NULL,UNIQUE(work_id,agreement_id,item_key));
CREATE TABLE measurements(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),item_id uuid NOT NULL REFERENCES items,book_ref text NOT NULL,entry jsonb NOT NULL,entered_by uuid REFERENCES officers,checked_by uuid REFERENCES officers,state text NOT NULL,version int NOT NULL DEFAULT 1,CHECK(entered_by<>checked_by));
-- Each lot is an immutable, disjoint slice of accepted scope. Only fungible quantities within a lot.
CREATE TABLE lots(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),item_id uuid NOT NULL REFERENCES items,measurement_id uuid REFERENCES measurements,scope_key text NOT NULL UNIQUE,capacity qty NOT NULL CHECK(capacity>0),used qty NOT NULL DEFAULT 0 CHECK(used<=capacity),frozen boolean NOT NULL DEFAULT false,version int NOT NULL DEFAULT 1);
CREATE TABLE decisions(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),work_id uuid NOT NULL REFERENCES works,scope_key text NOT NULL,rule_id uuid REFERENCES rule_versions,input_hash text NOT NULL,evaluated_at timestamptz NOT NULL DEFAULT now(),result jsonb NOT NULL,version int NOT NULL DEFAULT 1,UNIQUE(work_id,scope_key,input_hash));
CREATE TABLE claims(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),claim_no text UNIQUE,bill_type text NOT NULL,payee_ref text NOT NULL,phase text NOT NULL CHECK(phase IN ('draft','submitted','returned','approved','cancelled','rejected')),revision int NOT NULL DEFAULT 1,gross paise NOT NULL,net paise,version int NOT NULL DEFAULT 1);
CREATE TABLE claim_revisions(claim_id uuid REFERENCES claims,revision int,body jsonb NOT NULL,at_time timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(claim_id,revision));
CREATE TABLE allocations(claim_id uuid REFERENCES claims,lot_id uuid REFERENCES lots,amount qty NOT NULL CHECK(amount>0),state text NOT NULL CHECK(state IN ('held','frozen','converted','released')),PRIMARY KEY(claim_id,lot_id));
CREATE INDEX by_lot ON allocations(lot_id);
CREATE FUNCTION reserve_lot() RETURNS trigger LANGUAGE plpgsql SET search_path=kw,pg_catalog AS $$
DECLARE delta numeric;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'preserve allocation history'; END IF;
 delta:=CASE WHEN NEW.state='released' THEN 0 ELSE NEW.amount END;
 IF TG_OP='UPDATE' THEN
 IF (NEW.lot_id,NEW.claim_id) IS DISTINCT FROM (OLD.lot_id,OLD.claim_id) OR OLD.state='converted' THEN RAISE EXCEPTION 'immutable coverage'; END IF;
 delta:=delta-CASE WHEN OLD.state='released' THEN 0 ELSE OLD.amount END;
 END IF;
 UPDATE lots SET used=used+delta,version=version+1 WHERE id=NEW.lot_id AND (NOT frozen OR NEW.state IN ('frozen','released')) AND used+delta BETWEEN 0 AND capacity;
 IF NOT FOUND THEN RAISE EXCEPTION 'lot unavailable' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER reserve AFTER INSERT OR UPDATE OR DELETE ON allocations FOR EACH ROW EXECUTE FUNCTION reserve_lot();
CREATE TABLE obligations(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),work_id uuid NOT NULL REFERENCES works,scope_key text NOT NULL,kind text NOT NULL,state text NOT NULL,due_at timestamptz,rule_id uuid REFERENCES rule_versions,UNIQUE(work_id,scope_key,kind));
CREATE TABLE tasks(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),obligation_id uuid NOT NULL REFERENCES obligations,claim_id uuid REFERENCES claims,stage text NOT NULL,state text NOT NULL,owner uuid REFERENCES assignments,recipient uuid REFERENCES assignments,entered_at timestamptz NOT NULL,due_at timestamptz,exited_at timestamptz,version int NOT NULL DEFAULT 1,CHECK(exited_at IS NULL OR exited_at>=entered_at));
CREATE INDEX queue ON tasks(owner,due_at) WHERE exited_at IS NULL;
CREATE INDEX due_scan ON tasks(due_at) WHERE exited_at IS NULL;
CREATE TABLE intervals(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),task_id uuid NOT NULL REFERENCES tasks,kind text NOT NULL,reason text NOT NULL,assignment_id uuid REFERENCES assignments,period tstzrange NOT NULL,review_at timestamptz);
CREATE TABLE evidence(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),work_id uuid NOT NULL REFERENCES works,claim_id uuid REFERENCES claims,item_id uuid REFERENCES items,artifact_id uuid NOT NULL REFERENCES artifacts,kind text NOT NULL,supersedes uuid REFERENCES evidence,state text NOT NULL,reviewer uuid REFERENCES officers,reason text,version int NOT NULL DEFAULT 1);
CREATE TABLE settlements(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),claim_id uuid NOT NULL UNIQUE REFERENCES claims,net paise NOT NULL,disputed boolean NOT NULL DEFAULT false,version int NOT NULL DEFAULT 1);
CREATE TABLE ledger(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),source_id uuid NOT NULL REFERENCES sources,event_ref text NOT NULL,kind text NOT NULL CHECK(kind IN ('instruction','credit','failed','reversal','tax','retention','recovery')),payee_ref text NOT NULL,amount paise NOT NULL CHECK(amount>0),original uuid REFERENCES ledger,at_time timestamptz NOT NULL,UNIQUE(source_id,event_ref),CHECK((kind='reversal')=(original IS NOT NULL)),CHECK(original IS DISTINCT FROM id));
CREATE TABLE matches(settlement_id uuid REFERENCES settlements,event_id uuid REFERENCES ledger,amount paise NOT NULL CHECK(amount>0),reason text NOT NULL,PRIMARY KEY(settlement_id,event_id));
CREATE VIEW balances AS SELECT s.id,s.net,s.disputed,COALESCE(sum(CASE l.kind WHEN 'credit' THEN m.amount WHEN 'reversal' THEN -m.amount ELSE 0 END),0) AS confirmed_net FROM settlements s LEFT JOIN matches m ON m.settlement_id=s.id LEFT JOIN ledger l ON l.id=m.event_id GROUP BY s.id;
CREATE TABLE alerts(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),task_id uuid NOT NULL REFERENCES tasks,policy_key text NOT NULL,tier int NOT NULL,recipient uuid NOT NULL REFERENCES assignments,state text NOT NULL,details jsonb NOT NULL,version int NOT NULL DEFAULT 1,UNIQUE(task_id,policy_key,tier,recipient));
CREATE TABLE dependencies(task_id uuid REFERENCES tasks,resource_key text NOT NULL,state text NOT NULL,PRIMARY KEY(task_id,resource_key));
CREATE TABLE plans(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),kind text NOT NULL,owner_id uuid NOT NULL REFERENCES officers,inputs jsonb NOT NULL,result jsonb NOT NULL,expires_at timestamptz NOT NULL,version int NOT NULL DEFAULT 1);
CREATE TABLE jobs(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),kind text NOT NULL,owner_id uuid REFERENCES officers,state text NOT NULL,details jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE idempotency(principal text,operation text,key uuid,request_hash text NOT NULL,response jsonb,expires_at timestamptz NOT NULL,PRIMARY KEY(principal,operation,key));
CREATE TABLE outbox(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),dedupe_key text UNIQUE NOT NULL,topic text NOT NULL,payload jsonb NOT NULL,available_at timestamptz NOT NULL DEFAULT now(),attempts int NOT NULL DEFAULT 0,leased_until timestamptz,delivered_at timestamptz);
CREATE INDEX pending ON outbox(available_at) WHERE delivered_at IS NULL;
CREATE TABLE receipts(consumer text,event_id uuid,processed_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(consumer,event_id));
CREATE TABLE audit(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),request_id uuid NOT NULL,entity_id uuid NOT NULL,actor_ref text NOT NULL,action text NOT NULL,body jsonb NOT NULL,at_time timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE INDEX history ON audit(entity_id,at_time,id);
CREATE FUNCTION keep_event() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'append only'; END $$;
CREATE TRIGGER protect_audit BEFORE UPDATE OR DELETE ON audit FOR EACH ROW EXECUTE FUNCTION keep_event();
CREATE TRIGGER protect_ledger BEFORE UPDATE OR DELETE ON ledger FOR EACH ROW EXECUTE FUNCTION keep_event();
CREATE TRIGGER protect_matches BEFORE UPDATE OR DELETE ON matches FOR EACH ROW EXECUTE FUNCTION keep_event();
-- Per-event and per-claim caps. Always lock settlement, then original event, then incoming event.
CREATE FUNCTION check_match() RETURNS trigger LANGUAGE plpgsql SET search_path=kw,pg_catalog AS $$
DECLARE e ledger%ROWTYPE; orig ledger%ROWTYPE; expected text; allocated numeric; ceiling_amt numeric;
BEGIN
 SELECT c.payee_ref INTO STRICT expected FROM settlements s JOIN claims c ON s.claim_id=c.id WHERE s.id=NEW.settlement_id AND c.phase='approved' FOR UPDATE OF s;
 SELECT * INTO STRICT e FROM ledger WHERE id=NEW.event_id;
 IF e.payee_ref<>expected OR e.kind NOT IN ('credit','reversal') THEN RAISE EXCEPTION 'not vendor credit or reversal' USING ERRCODE='23514'; END IF;
 IF e.kind='reversal' THEN
 SELECT * INTO STRICT orig FROM ledger WHERE id=e.original FOR UPDATE;
 IF orig.kind<>'credit' OR orig.payee_ref<>expected THEN RAISE EXCEPTION 'incorrect original credit' USING ERRCODE='23514'; END IF;
 SELECT amount INTO ceiling_amt FROM matches WHERE event_id=e.original AND settlement_id=NEW.settlement_id;
 SELECT coalesce(sum(m.amount),0) INTO allocated FROM matches m JOIN ledger r ON r.id=m.event_id WHERE m.settlement_id=NEW.settlement_id AND r.original=e.original;
 IF ceiling_amt IS NULL OR allocated+NEW.amount>ceiling_amt THEN RAISE EXCEPTION 'excess reversal' USING ERRCODE='23514'; END IF;
 END IF;
 PERFORM 1 FROM ledger WHERE id=e.id FOR UPDATE;
 SELECT coalesce(sum(amount),0) INTO allocated FROM matches WHERE event_id=e.id;
 IF allocated+NEW.amount>e.amount THEN RAISE EXCEPTION 'amount exceeds event' USING ERRCODE='23514'; END IF;
 UPDATE settlements SET version=version+1 WHERE id=NEW.settlement_id;
 RETURN NEW;
END $$;
CREATE TRIGGER match_limits BEFORE INSERT ON matches FOR EACH ROW EXECUTE FUNCTION check_match();
COMMIT;
