package service

import (
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func (q *req) artifact(id string) M {
	return q.one("select jsonb_build_object('id',id,'version',version,'state',state,'sha256',sha256,'expiresAt',expires_at,'receivedBytes',octet_length(content)) from artifacts where id=$1 and (uploader=$2 or exists(select from evidence e where e.artifact_id=$1 and kw.visible_work(e.work_id)))", id, q.user)
}
func (q *req) content(id string) []byte {
	var data []byte
	check(q.scan("select content from artifacts where id=$1 and state='clean' and (uploader=$2 or exists(select from evidence e where e.artifact_id=$1 and kw.visible_work(e.work_id)) or (kw.is_district() and $3 and metadata->>'kind'='import' and exists(select from batches where artifact_id=$1)) or (kw.is_district() and $4 and metadata->>'kind'='policy' and exists(select from rule_versions where source_doc=$1)))", id, q.user, q.allowed("publish"), q.allowed("policy_review")).Scan(&data))
	return data
}
func (q *req) verifyEvidence(w string, ids any) {
	for _, id := range list(ids) {
		require(q.str("select count(*)::text from evidence where work_id=$1 and id=$2 and state='accepted'", w, id) == "1", "Evidence missing or unverified for this work")
	}
}
func (q *req) documents() any {
	id, b := q.id, q.body
	switch q.path {
	case "/artifacts":
		input(b["kind"] == "evidence" || b["kind"] == "import" || b["kind"] == "policy", "Unsupported upload purpose")
		if b["kind"] == "import" {
			q.must("ingest")
			input(importMIME[get(b, "mime")] != "", "Use CSV, JSON, XML or XLSX")
		} else if b["kind"] == "policy" {
			q.must("policy")
			input(q.Mode == "test", "Test policies only")
		} else {
			input(b["workId"] != nil, "Evidence work ID required")
			q.workArg(b, "workId")
		}
		id = q.str("insert into artifacts(uploader,object_key,sha256,state,metadata,expires_at) values($1,$2,$3,'awaiting_upload',$4,$5) returning id::text", q.user, uid(), b["sha256"], b, q.now.Add(time.Hour))
		return q.artifact(id)
	case "/artifacts/{artifactId}/content", "/artifacts/{artifactId}/chunks":
		var stored []byte
		var meta M
		check(q.scan("select metadata,content from artifacts where id=$1 and uploader=$2 and state='awaiting_upload' and expires_at>$3 for update", id, q.user, q.now).Scan(&meta, &stored))
		data := q.data
		if b != nil {
			var e error
			data, e = base64.StdEncoding.DecodeString(get(b, "data"))
			input(e == nil && len(data) > 0, "Expected base64 chunk")
			require(len(stored) == num(b["offset"]), "Check receivedBytes before retrying")
		} else {
			input(len(stored) == 0 && len(data) == num(meta["bytes"]), "Use a complete upload")
		}
		stored = append(stored, data...)
		input(len(stored) <= num(meta["bytes"]), "Size mismatch")
		state := "awaiting_upload"
		if len(stored) == num(meta["bytes"]) {
			input(hash(stored) == meta["sha256"], "Digest mismatch")
			// Register validation belongs to staging so the reviewer can inspect
			// rejected and incomplete rows alongside the original digest.
			if meta["kind"] != "import" {
				input(q.Mode == "test", "Pilot evidence uploads disabled until antivirus integration")
				input(http.DetectContentType(stored) == meta["mime"] && has([]string{"image/jpeg", "image/png", "application/pdf"}, get(meta, "mime")), "Unsupported file signature")
			}
			state = "clean"
		}
		q.exec("update artifacts set content=$2,state=$3,version=version+1 where id=$1", id, stored, state)
		if b != nil {
			return q.artifact(id)
		}
		return q.job("upload", []string{id})
	case "/artifacts/{artifactId}/download":
		q.content(id)
		return M{"url": "/api/v1/artifacts/" + id + "/content", "expiresAt": q.now.Add(5 * time.Minute)}
	case "/evidence":
		art := get(b, "artifactId")
		w := q.workArg(b, "workId")
		require(q.exec("update artifacts set metadata=metadata||$4::jsonb where id=$1 and uploader=$2 and state='clean' and metadata->>'workId'=$3 and metadata->>'kind'='evidence' and not exists(select from evidence where artifact_id=$1)", art, q.user, w, M{"capture": b["capture"]}) == 1, "Invalid or already linked upload")
		if b["claimId"] != nil {
			require(q.str("select work_id::text from claims where id=$1", b["claimId"]) == w, "Wrong claim")
		}
		if b["itemId"] != nil {
			require(q.str("select work_id::text from items where id=$1", b["itemId"]) == w, "Wrong item")
		}
		rev := 1
		if prev := b["supersedesId"]; prev != nil {
			old := q.one(evidenceSQL+"where id=$1", prev)
			require(old["workId"] == w && old["kind"] == b["kind"] && old["state"] == "rejected", "Only a rejected matching document may be superseded")
			rev = num(old["revision"]) + 1
			q.exec("update evidence set state='superseded',version=version+1 where id=$1", prev)
		}
		id = q.str("insert into evidence(work_id,claim_id,item_id,artifact_id,kind,supersedes,state,creator,revision) values($1,$2,$3,$4,$5,$6,'pending',$7,$8) returning id::text", w, b["claimId"], b["itemId"], art, b["kind"], b["supersedesId"], q.user, rev)
		q.audit(w, get(b, "claimId"), id, "EvidenceReceived", nil)
		return q.one(evidenceSQL+"where id=$1", id)
	case "/evidence/{evidenceId}/review":
		m := q.one(evidenceSQL+"where id=$1", id)
		q.lock(m)
		w := get(m, "workId")
		state := "rejected"
		if b["accept"] == true {
			state = "accepted"
		}
		require(q.exec("update evidence set reviewer=$2,state=$3,reason=$4,version=version+1 where id=$1 and state='pending' and creator<>$2", id, q.user, state, b["reason"]) == 1, "Cannot review own or final evidence")
		q.audit(w, get(m, "claimId"), id, "EvidenceReviewed", b)
		q.evaluate(w)
		return q.one(evidenceSQL+"where id=$1", id)
	case "/evidence/requests":
		ids := []string{}
		for _, v := range list(b["items"]) {
			x := v.(M)
			w := q.workArg(x, "workId")
			t := q.str("select id::text from task_api where work_id=$1 and stage='quality' and exited_at is null limit 1", w)
			q.alert(t, q.owner("qc"), 0, q.now, get(x, "reportRef"), q.key)
			q.audit(w, "", t, "ReportRequested", b)
			ids = append(ids, t)
		}
		return q.job("reports", ids)
	case "/measurements":
		w := q.workArg(b, "workId")
		sn := q.snapshot(w)
		x := sn["row"].(M)
		require(sn["item"] == b["itemId"] && x["unit"] == b["unit"] && d(b["toQty"]).GreaterThan(d(b["fromQty"])) && d(b["toQty"]).LessThanOrEqual(d(x["capQty"])), "Check item, unit or scope")
		q.verifyEvidence(w, b["evidenceIds"])
		id = q.str("insert into measurements(item_id,book_ref,entry,entered_by,state) values($1,$2,$3,$4,'pending') returning id::text", b["itemId"], b["bookRef"], b, q.user)
		q.audit(w, "", id, "MeasurementRecorded", nil)
		return q.one(measurementSQL+"where m.id=$1", id)
	case "/measurements/{measurementId}/check":
		m := q.one(measurementSQL+"where m.id=$1", id)
		q.lock(m)
		entry := m["entry"].(M)
		w := get(entry, "workId")
		q.verifyEvidence(w, b["evidenceIds"])
		require(q.str("select entered_by::text from measurements where id=$1", id) != q.user, "Independent review required")
		x := q.snapshot(w)["row"].(M)
		// A decided measurement takes a new check only when its verification no longer matches the register.
		require(m["state"] == "pending" || !q.verifiedNow(w, x, d(x["measuredQty"]), id), "Independent review required")
		decision := "rejected"
		if b["accept"] == true {
			decision = "verified"
			require(entry["fromQty"] == "0" && d(entry["toQty"]).GreaterThanOrEqual(d(x["measuredQty"])), "Prototype accepts cumulative measurements only")
		}
		ids := []string{}
		for _, e := range list(b["evidenceIds"]) {
			ids = append(ids, fmt.Sprint(e))
		}
		record := q.str("select coalesce(source_record::text,'') from works where id=$1", w)
		// Append-only overlay. The register snapshot is never written here.
		q.exec("insert into verifications(measurement_id,work_id,source_record_id,scope_fingerprint,unit,verified_qty,decision,evidence_ids,evidence_digest,officer_id,reason) values($1,$2,nullif($3,'')::uuid,$4,$5,$6::text::numeric,$7,$8::uuid[],$9,$10,$11)",
			id, w, record, scopeFingerprint(x), x["unit"], entry["toQty"], decision, ids, q.evidenceDigest(ids), q.user, get(b, "reason"))
		if decision == "rejected" && x["checked"] == true {
			// The register says checked and this officer rejects it. Quarantine both for review, as a conflict.
			q.exec("insert into conflicts(work_id,field_key,refs) select $1,'verification',$2 where not exists(select from conflicts where work_id=$1 and resolution is null)", w, []any{q.snapshot(w)["source"]})
		}
		q.exec("update measurements set checked_by=$2,state=$3,version=version+1 where id=$1", id, q.user, decision)
		q.audit(w, "", id, "MeasurementChecked", b)
		q.evaluate(w)
		return q.one(measurementSQL+"where m.id=$1", id)
	}
	panic("unknown document command")
}
func (q *req) export() any {
	kind := get(q.body, "kind")
	input(len(q.body["filters"].(M)) == 0, "This release supports district-wide exports only")
	var rows []M
	switch kind {
	case "payments":
		q.must("finance")
		rows = q.all(moneySQL + " where kw.visible_work(work_id)")
	case "works":
		rows = q.works(false)
	case "audit":
		q.must("audit")
		rows = q.all(eventSQL + "where kw.visible_work(work_id) or (work_id is null and kw.is_district()) order by at_time")
	}
	buf := bytes.Buffer{}
	c := csv.NewWriter(&buf)
	check(c.Write([]string{"id", "code", "name", "phase", "record_json"}))
	for _, m := range rows {
		cells := []string{get(m, "id"), get(m, "code"), get(m, "name"), get(m, "state"), string(bytesOf(m))}
		for j, v := range cells {
			if strings.ContainsAny(strings.TrimSpace(v)[:min(1, len(strings.TrimSpace(v)))], "=+-@") {
				cells[j] = "'" + v
			}
		}
		check(c.Write(cells))
	}
	c.Flush()
	check(c.Error())
	id := q.str("insert into artifacts(uploader,object_key,sha256,state,metadata,content,expires_at) values($1,$2,$3,'clean',$4,$5,$6) returning id::text", q.user, uid(), hash(buf.Bytes()), q.body, buf.Bytes(), q.now.Add(time.Hour))
	return q.job("export", []string{id})
}
