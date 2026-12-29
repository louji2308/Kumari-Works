-- Rollback-only smoke test. No production data. Run in a disposable database.
BEGIN;
SET LOCAL search_path=kw,pg_catalog;
DO $$
DECLARE b uuid; w uuid; a uuid; i uuid; l uuid; f uuid; g uuid; s uuid; st uuid; cr uuid; rv uuid; oo uuid; mm uuid;
BEGIN
INSERT INTO blocks(code,labels) VALUES('TEST','{}') RETURNING id INTO b;
INSERT INTO works(code,block_id,scheme,labels,estimate,physical_state,contract_state) VALUES('TEST',b,'TEST','{}',100000000,'ongoing','active') RETURNING id INTO w;
INSERT INTO agreements(reference,version,valid_during,basis,terms) VALUES('TEST',1,'[2026-01-01,)','running','{}') RETURNING id INTO a;
INSERT INTO items(work_id,agreement_id,item_key,unit,approved_qty,rate) VALUES(w,a,'pipe','m',800,125000) RETURNING id INTO i;
INSERT INTO lots(item_id,scope_key,capacity) VALUES(i,'test-pipe',800) RETURNING id INTO l;
INSERT INTO claims(bill_type,payee_ref,phase,gross) VALUES('part','vendor1','approved',62500000) RETURNING id INTO f;
INSERT INTO claims(bill_type,payee_ref,phase,gross) VALUES('part','vendor1','draft',12500000) RETURNING id INTO g;
INSERT INTO allocations VALUES(f,l,500,'converted');
BEGIN
INSERT INTO allocations VALUES(g,l,301,'held');
RAISE EXCEPTION 'over-allocation accepted';
EXCEPTION WHEN check_violation THEN NULL; END;
INSERT INTO allocations VALUES(g,l,100,'held');
IF (SELECT capacity-used FROM lots WHERE id=l)<>200 THEN RAISE EXCEPTION 'wrong reservation';END IF;
UPDATE allocations SET state='released' WHERE claim_id=g;
IF (SELECT capacity-used FROM lots WHERE id=l)<>300 THEN RAISE EXCEPTION 'wrong release';END IF;
INSERT INTO sources(code,kind,config_ref,status) VALUES('TEST','account','test','current') RETURNING id INTO s;
INSERT INTO settlements(claim_id,net) VALUES(f,25000000) RETURNING id INTO st;
INSERT INTO ledger(source_id,event_ref,kind,payee_ref,amount,at_time) VALUES(s,'c','credit','vendor1',25000000,now()) RETURNING id INTO cr;
INSERT INTO matches VALUES(st,cr,25000000,'confirmed');
INSERT INTO ledger(source_id,event_ref,kind,payee_ref,amount,original,at_time) VALUES(s,'r','reversal','vendor1',5000000,cr,now()) RETURNING id INTO rv;
INSERT INTO matches VALUES(st,rv,5000000,'reopened');
IF (SELECT net-confirmed_net FROM balances WHERE id=st)<>5000000 THEN RAISE EXCEPTION 'bad balance';END IF;
IF (SELECT used FROM lots WHERE id=l)<>500 THEN RAISE EXCEPTION 'reversal changed coverage';END IF;
BEGIN
 INSERT INTO matches VALUES(st,cr,1,'duplicate');
 RAISE EXCEPTION 'duplicate credit';
EXCEPTION WHEN check_violation OR unique_violation THEN NULL; END;
INSERT INTO ledger(source_id,event_ref,kind,payee_ref,amount,original,at_time) VALUES(s,'rx','reversal','vendor1',25000000,cr,now()) RETURNING id INTO rv;
BEGIN
 INSERT INTO matches VALUES(st,rv,25000000,'too much');
 RAISE EXCEPTION 'reversed twice';
EXCEPTION WHEN check_violation THEN NULL; END;
INSERT INTO ledger(source_id,event_ref,kind,payee_ref,amount,at_time) VALUES(s,'other','credit','vendor2',5000000,now()) RETURNING id INTO rv;
BEGIN
 INSERT INTO matches VALUES(st,rv,5000000,'wrong vendor');
 RAISE EXCEPTION 'wrong payee';
EXCEPTION WHEN check_violation THEN NULL; END;
-- The verification overlay is append-only: rows cannot be rewritten, deleted or truncated.
INSERT INTO officers(subject,display_name) VALUES('check-officer','Check officer') RETURNING id INTO oo;
INSERT INTO measurements(item_id,book_ref,entry,state) VALUES(i,'MB-CHECK','{}','pending') RETURNING id INTO mm;
INSERT INTO verifications(measurement_id,work_id,scope_fingerprint,unit,verified_qty,decision,evidence_digest,officer_id) VALUES(mm,w,'fp','m',800,'verified','digest',oo);
BEGIN
 UPDATE verifications SET reason='rewritten' WHERE measurement_id=mm;
 RAISE EXCEPTION 'update allowed';
EXCEPTION WHEN OTHERS THEN IF SQLERRM<>'append only' THEN RAISE; END IF; END;
BEGIN
 DELETE FROM verifications WHERE measurement_id=mm;
 RAISE EXCEPTION 'delete allowed';
EXCEPTION WHEN OTHERS THEN IF SQLERRM<>'append only' THEN RAISE; END IF; END;
BEGIN
 TRUNCATE verifications;
 RAISE EXCEPTION 'truncate allowed';
EXCEPTION WHEN OTHERS THEN IF SQLERRM<>'append only' THEN RAISE; END IF; END;
RAISE NOTICE 'KW SMOKE PASS';
END $$;
SELECT 'KW SMOKE PASS' AS result;
ROLLBACK;
