package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"github.com/shopspring/decimal"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const cols = "code,name,block,scheme,basis,progressBps,triggerBps,estimatePaise,capQty,measuredQty,coveredQty,reservedQty,ratePaise,checked,qc,scopeApproved,registerComplete,revision,agreement,bookRef,unit,asOf"

func d(x any) decimal.Decimal {
	a, e := decimal.NewFromString(fmt.Sprint(x))
	input(e == nil && a.Exponent() >= -6 && a.Exponent() <= 0 && !a.IsNegative() && a.LessThan(decimal.New(1, 12)), "Use non-negative fixed quantities, up to six decimal places")
	return a
}
func gross(amount decimal.Decimal, rate int) int {
	x := amount.Mul(decimal.NewFromInt(int64(rate)))
	input(x.Equal(x.Truncate(0)) && x.LessThanOrEqual(decimal.NewFromInt(9007199254740991)), "Amount needs review for precision or range")
	return int(x.IntPart())
}
func parseCSV(raw []byte) []M {
	input(utf8.Valid(raw), "Use UTF-8 CSV")
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	r := csv.NewReader(bytes.NewReader(raw))
	r.TrimLeadingSpace = true
	rows, e := r.ReadAll()
	var syntax *csv.ParseError
	if errors.As(e, &syntax) {
		fail(422, "INVALID", "Row "+strconv.Itoa(syntax.Line)+": malformed CSV")
	}
	input(e == nil && len(rows) > 1 && len(rows) <= 1001, "Provide 1 to 1000 valid CSV rows")
	input(strings.Join(rows[0], ",") == cols, "Use the exact columns in examples/works.csv")
	a := []M{}
	seen := map[string]bool{}
	for i, row := range rows[1:] {
		atRow(i+2, func() {
			x := M{}
			for j, v := range row {
				v = strings.TrimSpace(v)
				input(v != "" && len(v) <= 250, "Blank or long cell")
				x[rows[0][j]] = v
			}
			code := get(x, "code")
			input(!seen[code], "Duplicate work "+code)
			seen[code] = true
			for _, k := range []string{"progressBps", "triggerBps", "estimatePaise", "ratePaise", "revision"} {
				n := num(x[k])
				input(n >= 0 && n <= 9007199254740991, "Integer out of range")
				x[k] = n
			}
			for _, k := range []string{"checked", "scopeApproved", "registerComplete"} {
				input(x[k] == "true" || x[k] == "false", "Use true or false for "+k)
				x[k] = x[k] == "true"
			}
			input(has([]string{"running", "single", "monthly", "service", "retention", "advance", "milestone"}, get(x, "basis")), "Unknown basis")
			input(has([]string{"accepted", "missing", "rejected", "not_required"}, get(x, "qc")), "Unknown QC state")
			input(num(x["triggerBps"]) <= 10000 && num(x["progressBps"]) <= 10000 && num(x["ratePaise"]) > 0 && num(x["revision"]) > 0, "Invalid progress, rate or revision")
			cap := d(x["capQty"])
			measured := d(x["measuredQty"])
			used := d(x["coveredQty"]).Add(d(x["reservedQty"]))
			input(cap.IsPositive() && used.LessThanOrEqual(measured), "Prior scope exceeds measured quantity")
			gross(measured, num(x["ratePaise"]))
			if x["asOf"] != "TEST_NOW" {
				_, e := time.Parse(time.RFC3339, get(x, "asOf"))
				input(e == nil, "Invalid asOf")
			}
			a = append(a, x)
		})
	}
	return a
}

// atRow prefixes a row-level validation failure with its CSV line, so the operator can find the row.
// Only the line number is added. The row contents never reach the error response.
func atRow(line int, validate func()) {
	defer func() {
		if v := recover(); v != nil {
			if is, ok := v.(issue); ok {
				is.detail = "Row " + strconv.Itoa(line) + ": " + is.detail
				panic(is)
			}
			panic(v)
		}
	}()
	validate()
}
func (a *App) load(ctx context.Context) ([]byte, error) {
	if a.Source != "" {
		if !strings.HasPrefix(a.Source, "https://") && !(a.Mode == "test" && strings.HasPrefix(a.Source, "http://127.0.0.1:")) {
			return nil, fmt.Errorf("source requires https")
		}
		r, e := http.NewRequestWithContext(ctx, "GET", a.Source, nil)
		if e != nil {
			return nil, e
		}
		if token := os.Getenv("KW_SOURCE_TOKEN"); token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		cl := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, e := cl.Do(r)
		if e != nil {
			return nil, e
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil, fmt.Errorf("source returned %d", res.StatusCode)
		}
		return io.ReadAll(io.LimitReader(res.Body, 8388609))
	}
	return os.ReadFile(a.SourceFile)
}

// scopeFingerprint is what a local verification is bound to. A revision that leaves these fields unchanged keeps the checks valid.
func scopeFingerprint(x M) string {
	return hash(bytesOf([]any{x["code"], x["block"], x["scheme"], x["agreement"], x["unit"], x["capQty"], x["basis"]}))
}

// evidenceDigest changes when a bound evidence record is revised or changes state.
func (q *req) evidenceDigest(ids []string) string {
	return hash(bytesOf(q.all(`select jsonb_build_object('id',id,'revision',revision,'state',state) from evidence where id = any($1::uuid[]) order by id`, ids)))
}

// verifiedNow reports whether the latest decision for a measurement (or for every measurement of the work when
// measurement is empty) is 'verified' and still matches the register: scope, unit, quantity and evidence.
func (q *req) verifiedNow(w string, x M, measured decimal.Decimal, measurement string) bool {
	fp := scopeFingerprint(x)
	for _, v := range q.all(`select distinct on (measurement_id) jsonb_build_object('decision',decision,'qty',verified_qty::text,'fp',scope_fingerprint,'unit',unit,'digest',evidence_digest,'ids',to_jsonb(evidence_ids)) from verifications where work_id=$1 and ($2='' or measurement_id::text=$2) order by measurement_id,seq desc`, w, measurement) {
		if get(v, "decision") != "verified" || get(v, "fp") != fp || get(v, "unit") != get(x, "unit") || !d(get(v, "qty")).Equal(measured) {
			continue
		}
		ids := []string{}
		for _, id := range list(v["ids"]) {
			ids = append(ids, fmt.Sprint(id))
		}
		if q.evidenceDigest(ids) == get(v, "digest") {
			return true
		}
	}
	return false
}

func (q *req) hasVerification(w string) bool {
	return q.str("select exists(select from verifications where work_id=$1)::text", w) == "true"
}

// requireAuthoritative stops reservations, submissions and approvals while the register cannot be
// revalidated (degraded, conflicted or missing). Cancel and reject remain available.
func (q *req) requireAuthoritative() {
	require(q.str("select status from sources where code='register'") == "current", "Source revalidation required before this step")
}
func (q *req) sourceID() string { return q.str("select id::text from sources where code='register'") }
func (q *req) apply(raw []byte, artifact string) M {
	input(len(raw) <= 8<<20, "Source too large")
	data := parseCSV(raw)
	source := q.sourceID()
	batch := q.str("insert into batches(source_id,artifact_id,checksum,state,summary) values($1,nullif($2,'')::uuid,$3,'committed',$4) on conflict(source_id,checksum) do update set state='committed',summary=coalesce(batches.summary,excluded.summary) returning id::text", source, artifact, hash(raw), M{"rows": len(data)})
	// Any state other than current, including degraded and conflict, is re-evaluated once a valid snapshot is applied.
	recovering := q.str("select status from sources where code='register'") != "current"
	q.exec("update sources set status='current',last_error_code=null,degraded_since=null where code='register'")
	var changed int
	for _, x := range data {
		code := get(x, "code")
		basis := get(x, "basis")
		at := q.now
		if x["asOf"] == "TEST_NOW" {
			input(q.Mode == "test", "TEST_NOW is for isolated tests only")
		} else {
			at, _ = time.Parse(time.RFC3339, get(x, "asOf"))
			input(!at.After(q.now.Add(5*time.Minute)), "Future watermark")
		}
		old := q.all("select r.payload from works w join source_records r on w.source_record=r.id where w.code=$1", code)
		if len(old) > 0 {
			prev := old[0]
			if hash(bytesOf(prev)) == hash(bytesOf(x)) {
				continue
			}
			require(num(prev["revision"]) < num(x["revision"]), "A source changed without a newer revision: "+code)
			for _, k := range []string{"agreement", "ratePaise", "unit", "basis", "block", "scheme", "triggerBps", "capQty"} {
				require(get(prev, k) == get(x, k), "Contract or scope change requires independent review")
			}
		}
		changed++
		rec := q.str("insert into source_records(source_id,batch_id,kind,external_key,revision,effective_at,digest,payload) values($1,$2,'snapshot',$3,$4,$5,$6,$7) returning id::text", source, batch, code, get(x, "revision"), at, hash(bytesOf(x)), x)
		block := q.str("insert into blocks(code,labels) values($1,$2) on conflict(code) do update set labels=excluded.labels returning id::text", x["block"], M{"en": x["block"]})
		state := "ongoing"
		if num(x["progressBps"]) == 10000 {
			state = "completed"
		}
		w := q.str("insert into works(code,block_id,scheme,labels,estimate,progress_bps,physical_state,contract_state,source_record) values($1,$2,$3,$4,$5,$6,$7,'open',$8) on conflict(code) do update set labels=excluded.labels,progress_bps=excluded.progress_bps,physical_state=excluded.physical_state,estimate=excluded.estimate,source_record=excluded.source_record,version=works.version+1 returning id::text", code, block, x["scheme"], M{"en": x["name"]}, num(x["estimatePaise"]), num(x["progressBps"]), state, rec)
		q.exec("insert into source_snapshots values($1,$2,$3,$4) on conflict(work_id) do update set row_data=excluded.row_data,updated_at=excluded.updated_at", w, x, source, at)
		if len(old) == 0 {
			ag := q.str("insert into agreements(reference,version,valid_during,basis,terms) values($1,1,daterange(current_date,null),$2,$3) returning id::text", code+"/"+get(x, "agreement"), basis, x)
			item := q.str("insert into items(work_id,agreement_id,item_key,unit,approved_qty,rate) values($1,$2,'01',$3,$4::text::numeric,$5) returning id::text", w, ag, x["unit"], x["capQty"], num(x["ratePaise"]))
			q.exec("insert into lots(item_id,scope_key,capacity) values($1,$2,$3::text::numeric)", item, w, x["capQty"])
		}
		q.audit(w, "", w, "SourcePublished", M{"reason": code + " revision " + get(x, "revision")})
		q.evaluate(w)
	}
	if recovering {
		for _, m := range q.all("select jsonb_build_object('id',id) from works") {
			q.evaluate(get(m, "id"))
		}
	}
	q.exec("update sources set status='current',last_success=$1,complete_through=(select min(updated_at) from source_snapshots),cursor_token=$2 where id=$3", q.now, hash(raw), source)
	return M{"changed": changed, "rows": len(data), "batchId": batch}
}
func (q *req) snapshot(w string) M {
	return q.one(`select jsonb_build_object('row',s.row_data,'asOf',s.updated_at,'item',i.id,'lot',l.id,'used',l.used::text,'localCovered',coalesce((select sum(amount) from allocations where lot_id=l.id and state='converted'),0)::text,'agreementId',i.agreement_id,'source',jsonb_build_object('source','register','externalKey',w.code,'revision',r.revision,'effectiveAt',r.effective_at,'observedAt',r.observed_at,'hash',r.digest)) from works w join source_snapshots s on s.work_id=w.id join items i on i.work_id=w.id join lots l on l.item_id=i.id join source_records r on r.id=w.source_record where w.id=$1`, w)
}
func (q *req) calculate(w string) M {
	sn := q.snapshot(w)
	x := sn["row"].(M)
	ref := sn["source"]
	at, _ := time.Parse(time.RFC3339, get(sn, "asOf"))
	basis := get(x, "basis")
	bill := "part"
	if basis == "single" {
		bill = "final"
	}
	measured := d(x["measuredQty"])
	// The local verification overlay decides. The register flag counts only while the work has no local history.
	checked := q.verifiedNow(w, x, measured, "")
	if !checked && x["checked"] == true && !q.hasVerification(w) {
		checked = true
	}

	qc := x["qc"]
	if qc == "missing" && q.str("select count(*)::text from evidence where work_id=$1 and kind='qc' and state='accepted' and claim_id is null", w) != "0" {
		qc = "accepted"
	}
	prior := d(x["coveredQty"]).Add(d(sn["localCovered"]))
	reserved := d(x["reservedQty"]).Add(d(sn["used"])).Sub(d(sn["localCovered"]))
	free := measured.Sub(prior).Sub(reserved)
	blockers := []M{}
	add := func(code, reason, action string) {
		blockers = append(blockers, M{"code": code, "reason": reason, "action": action, "sourceRefs": []any{ref}})
	}
	rule := q.policy(w)
	threshold := num(x["triggerBps"])
	if rule != nil {
		for _, z := range list(rule["spec"].(M)["milestones"]) {
			m := z.(M)
			switch m["trigger"] {
			case "progress_bps":
				threshold = max(threshold, num(m["value"]))
			case "certified_completion":
				threshold = 10000
			case "measured_quantity":
				if measured.LessThan(d(m["value"])) {
					add("not_due", "Quantity threshold not reached", "Review measurement")
				}
			default:
				add("unsupported", "Unimplemented milestone", "Review policy")
			}
		}
	}
	// Three separate tests. A conflict or incomplete register suppresses eligibility at once, whatever the age.
	// A watermark older than the freshness limit suppresses current eligibility but keeps history.
	// A degraded feed with a watermark inside the limit gives provisional eligibility, labelled as such.
	status := q.str("select status from sources where code='register'")
	fresh := q.now.Sub(at) <= time.Duration(q.freshness)*time.Hour
	provisional := false
	switch {
	case status == "conflict" || !x["registerComplete"].(bool) || (status != "current" && status != "degraded"):
		add("uncertain", "Register conflict or incomplete", "Refresh source")
	case !fresh:
		add("uncertain", "Source watermark is older than the freshness limit", "Refresh source")
	case status == "degraded":
		provisional = true
	}
	if !has([]string{"running", "single", "milestone"}, basis) {
		add("unsupported", "Basis needs an approved evaluator", "Review agreement")
	}
	if x["scopeApproved"] != true || measured.GreaterThan(d(x["capQty"])) {
		add("revision_required", "Scope needs sanction", "Review revision")
	}
	if free.IsNegative() || qc == "rejected" || q.str("select count(*)::text from conflicts where work_id=$1 and resolution is null", w) != "0" {
		add("disputed", "Coverage or quality conflict", "Resolve dispute")
	}
	if num(x["progressBps"]) < threshold || (basis == "single" && num(x["progressBps"]) < 10000) {
		add("not_due", "Milestone not reached", "Await progress")
	} else if measured.IsZero() {
		add("measurement_pending", "No measured quantity", "Record measurement")
	} else {
		if !checked {
			reason := "Independent check required"
			if q.hasVerification(w) {
				reason = "Local check required again: quantity, scope, unit or evidence changed, or the last check was rejected"
			}
			add("verification_pending", reason, "Verify measurement")
		}
		if qc == "missing" {
			add("evidence_missing", "QC report required", "Obtain QC report")
		}
		if free.IsZero() {
			if reserved.IsPositive() {
				add("reserved", "Scope in a draft", "Review reservation")
			} else {
				add("covered", "Already billed", "Follow existing claim")
			}
		}
	}
	state, action := "eligible_unbilled", "Prepare claim"
	if len(blockers) > 0 {
		state = get(blockers[0], "code")
		action = get(blockers[0], "action")
		free = decimal.Zero
	} else if provisional {
		state, action = "eligible_provisional", "Wait for source revalidation"
	}
	rate := num(x["ratePaise"])
	value := gross(free, rate)
	digest := hash(bytesOf([]any{sn, state, blockers, checked, qc, rule, provisional}))
	line := M{"workId": w, "lotId": sn["lot"], "itemId": sn["item"], "unit": x["unit"], "verifiedQty": measured.String(), "coveredQty": prior.String(), "reservedQty": reserved.String(), "freeQty": free.String(), "ratePaise": rate, "grossPaise": value}
	if !checked {
		line["verifiedQty"] = "0"
	}
	result := M{"workId": w, "scopeKey": w, "billType": bill, "state": state, "blockers": blockers, "lines": []M{line}, "nextAction": action, "grossPaise": value, "references": []any{ref}, "inputHash": digest, "provisional": provisional}
	if rule != nil {
		result["ruleId"] = rule["id"]
	}
	return result
}
func (q *req) evaluate(w string) M {
	result := q.calculate(w)
	h := get(result, "inputHash")
	old := q.all("select result from decisions where work_id=$1 and current and input_hash=$2", w, h)
	if len(old) > 0 {
		return old[0]
	}
	q.exec("update decisions set current=false where work_id=$1 and current", w)
	// A returning state must invalidate stale device decisions too.

	result["id"] = uid()
	result["version"] = 1
	result["evaluatedAt"] = q.now
	q.exec("insert into decisions(id,work_id,scope_key,input_hash,evaluated_at,result) values($1,$2,$3,$4,$5,$6)", result["id"], w, w, h, q.now, result)
	state := get(result, "state")
	stage := map[string]string{"eligible_unbilled": "draft", "eligible_provisional": "sync", "measurement_pending": "measure", "verification_pending": "check", "evidence_missing": "quality", "revision_required": "change", "uncertain": "sync", "disputed": "change", "unsupported": "change"}[state]
	if state == "disputed" {
		q.exec("insert into conflicts(work_id,field_key,refs) select $1,'scope_or_qc',$2 where not exists(select from conflicts where work_id=$1 and resolution is null)", w, result["references"])
	}
	q.setStage(w, "", stage, get(result, "nextAction"))
	q.audit(w, "", get(result, "id"), "EligibilityEvaluated", M{"reason": state})
	return result
}
func (q *req) sourceCommand() any {
	if q.path == "/test/batch" {
		return q.apply([]byte(get(q.body, "csv")), "")
	}
	if q.path == "/sources/{sourceId}/sync" {
		input(q.id == q.sourceID(), "Unknown source")
		return q.job("sync", nil)
	}
	if q.path == "/imports" {
		b := q.body
		input(b["sourceId"] == q.sourceID() && b["mappingVersion"] == "kw.csv.v1" && b["format"] == "csv", "Expected kw.csv.v1 and csv")
		buf := q.content(get(b, "artifactId"))
		rows := parseCSV(buf)
		id := q.str("insert into batches(source_id,artifact_id,checksum,state,summary) values($1,$2,$3,'preview',$4) on conflict(source_id,checksum) do update set artifact_id=coalesce(batches.artifact_id,excluded.artifact_id) returning id::text", b["sourceId"], b["artifactId"], hash(buf), M{"rows": len(rows), "creator": q.user})
		return q.job("preview", []string{id})
	}
	m := q.one("select jsonb_build_object('version',version,'checksum',checksum,'artifact',artifact_id,'state',state,'creator',summary->>'creator') from batches where id=$1", q.id)
	q.lock(m)
	require(m["state"] == "preview" && q.body["checksum"] == m["checksum"] && m["creator"] != q.user, "Different publisher and matching checksum required")
	id := get(m, "artifact")
	var buf []byte
	check(q.scan("select content from artifacts where id=$1 and state='clean'", id).Scan(&buf))
	q.apply(buf, id)
	q.exec("update batches set version=version+1 where id=$1", q.id)
	return q.job("publish", []string{q.id})
}
