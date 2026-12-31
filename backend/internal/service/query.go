package service

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const taskSQL = `select jsonb_strip_nulls(jsonb_build_object('id',t.id,'workId',work_id,'claimId',claim_id,'stage',stage,'state',state,'version',version,'localTask',local_task,'ownerRole',role_code,'ownerAssignmentId',owner,'recipientId',recipient,'action',action,'enteredAt',entered_at,'dueAt',due_at,'exitedAt',exited_at,'elapsedSeconds',greatest(0,extract(epoch from coalesce(exited_at,$1)-entered_at)::bigint),'chargeableSeconds',greatest(0,extract(epoch from coalesce(exited_at,$1)-entered_at)::bigint),'late',exited_at is null and due_at<$1,'blockers','[]'::jsonb,'allowedActions','[]'::jsonb)) from task_api t `
const claimSQL = `select jsonb_strip_nulls(jsonb_build_object('id',c.id,'version',c.version,'evidenceIds',(select body->'evidenceIds' from claim_revisions r where r.claim_id=c.id and r.revision=c.revision),'number',claim_no,'workIds',array[c.work_id],'billType',bill_type,'payeeRef',payee_ref,'agreementIds',array[i.agreement_id],'phase',phase,'revision',revision,'lines',jsonb_build_array(jsonb_build_object('lotId',l.id,'qty',a.amount::text)),'grossPaise',gross,'netPaise',net,'reservationState',a.state,'allowedActions','[]'::jsonb)) from claims c join allocations a on c.id=a.claim_id join lots l on l.id=a.lot_id join items i on i.id=l.item_id `
const moneySQL = `select jsonb_build_object('id',id,'version',version,'claimId',claim_id,'netPaise',net,'confirmedPaise',confirmed_net+reversed,'reversedPaise',reversed,'outstandingPaise',greatest(net-confirmed_net,0),'excessPaise',greatest(confirmed_net-net,0),'state',case when disputed or confirmed_net>net then 'disputed' when net=confirmed_net then 'settled' when reversed>0 then 'reopened' when confirmed_net>0 then 'partial' else 'awaiting' end) from money_api `
const assignmentSQL = `select jsonb_strip_nulls(jsonb_build_object('id',id,'version',version,'officerId',officer_id,'role',role_code,'blockIds',coalesce(scope->'blockIds','[]'::jsonb),'schemes',coalesce(scope->'schemes','[]'::jsonb),'limitPaise',limit_paise,'endsAt',upper(valid_during),'startsAt',lower(valid_during),'orderRef',order_ref,'acting',acting,'revoked',revoked_at is not null)) from assignments `
const evidenceSQL = `select jsonb_strip_nulls(jsonb_build_object('id',id,'version',version,'workId',work_id,'claimId',claim_id,'itemId',item_id,'artifactId',artifact_id,'revision',revision,'kind',kind,'state',state,'reason',reason,'supersedesId',supersedes,'capture',(select metadata->'capture' from artifacts where id=artifact_id))) from evidence `
const measurementSQL = `select jsonb_strip_nulls(jsonb_build_object('id',m.id,'version',m.version,'entry',entry,'state',m.state,'checkerId',checked_by,'lotIds',array[l.id])) from measurements m join lots l on m.item_id=l.item_id `
const alertSQL = `select jsonb_strip_nulls(jsonb_build_object('id',id,'version',version,'taskId',task_id,'recipientAssignmentId',recipient,'tier',tier,'reason',details->>'reason','dueAt',details->>'dueAt','status',state,'expectedResolution',details->>'expectedResolution')) from alerts `
const jobSQL = `select jsonb_strip_nulls(jsonb_build_object('id',id,'kind',kind,'state',state,'resourceIds',details->'resourceIds','errorCode',details->>'errorCode','createdAt',created_at)) from jobs `
const eventSQL = `select jsonb_strip_nulls(jsonb_build_object('id',id,'entityId',entity_id,'type',action,'at',at_time,'actorRef',actor_ref,'requestId',request_id,'reason',left(coalesce(nullif(body->>'reason',''),nullif(body->>'note',''),nullif(body->>'remarks',''),(select string_agg(concat_ws(' / ',d->>'field',d->>'reason'),', ') from jsonb_array_elements(body->'defects') d),action),500),'references','[]'::jsonb)) from audit `

func (q *req) task(id string) M {
	t := q.one(taskSQL+"where t.id=$2", q.now, id)
	q.requireWork(get(t, "workId"))
	return t
}
func (q *req) claim(id string) M {
	m := q.one(claimSQL+"where c.id=$1", id)
	q.requireWork(list(m["workIds"])[0].(string))
	return m
}
func (q *req) settlement(id string) M { return q.one(moneySQL+"where claim_id=$1", id) }
func (q *req) pg(a []M) M {
	start, n := 0, 25
	if v := q.r.URL.Query().Get("limit"); v != "" {
		n = num(v)
	}
	if v := q.r.URL.Query().Get("cursor"); v != "" {
		start = num(v)
	}
	input(start >= 0 && start <= len(a) && n > 0 && n <= 100, "Invalid page")
	t := min(start+n, len(a))
	m := M{"asOf": q.now, "total": len(a), "items": a[start:t]}
	if t < len(a) {
		m["nextCursor"] = strconv.Itoa(t)
	}
	return m
}
func (q *req) feeds() []M {
	return q.all(`select jsonb_strip_nulls(jsonb_build_object('sourceId',id,'source',code,'lastSuccess',last_success,'completeThrough',complete_through,'cursor',cursor_token,'degradedSince',degraded_since,'lastErrorCode',last_error_code,'state',case when status in ('degraded','conflict') then status when complete_through < $1::timestamptz-make_interval(hours => (select freshness_hours from runtime)) then 'stale' else status end)) from sources`, q.now)
}
func (q *req) works(query bool) []M {
	a := q.all(`select jsonb_strip_nulls(jsonb_build_object('id',w.id,'version',w.version,'code',w.code,'name',labels->>'en','blockId',w.block_id,'scheme',w.scheme,'estimatePaise',w.estimate,'physicalBps',progress_bps,'physicalState',physical_state,'basis',s.row_data->>'basis','contractState',contract_state,'retentionState','unknown','maintenanceState','unknown','activeTaskIds',array(select t.id from task_api t where t.work_id=w.id and exited_at is null order by t.due_at,t.id),'primaryStage',(select t.stage from task_api t where t.work_id=w.id and exited_at is null order by t.due_at,t.id limit 1),'allowedActions','[]'::jsonb,'freshness',jsonb_build_object('sourceId',s.source_id,'source','register','completeThrough',s.updated_at,'state',case when row_data->>'registerComplete'='false' then 'missing' when f.status='conflict' then 'conflict' when s.updated_at < $1::timestamptz-make_interval(hours => (select freshness_hours from runtime)) then 'stale' else f.status end))) from works w join source_snapshots s on s.work_id=w.id join sources f on f.id=s.source_id where kw.visible_work(w.id) order by w.code`, q.now)
	if !query {
		return a
	}
	v := q.r.URL.Query()
	out := []M{}
	for _, m := range a {
		ok := true
		for _, k := range []string{"blockId", "scheme", "workId"} {
			val := get(m, k)
			if k == "workId" {
				val = get(m, "id")
			}
			if v.Get(k) != "" && v.Get(k) != val {
				ok = false
			}
		}
		if !strings.Contains(strings.ToLower(get(m, "code")+" "+get(m, "name")+" "+get(m, "scheme")), strings.ToLower(v.Get("q"))) {
			ok = false
		}
		if ok {
			out = append(out, m)
		}
	}
	return out
}
func (q *req) register(kind string) any {
	works := q.works(true)
	v := q.r.URL.Query()
	members := map[string]bool{}
	for _, m := range works {
		members[get(m, "id")] = true
	}
	all := q.all(taskSQL+"order by due_at,t.id", q.now)
	officers := map[string]M{}
	for _, m := range q.all(assignmentSQL) {
		officers[get(m, "id")] = m
	}
	tasks := []M{}
	hits := map[string]bool{}
	late := map[string]bool{}
	lateClaims := map[string]bool{}
	counts := map[string]M{}
	taskFilter := false
	for _, k := range []string{"stage", "role", "officerId", "minDays", "maxDays", "lifecycle", "late", "claimId"} {
		if v.Get(k) != "" {
			taskFilter = true
		}
	}
	for _, t := range all {
		w := get(t, "workId")
		if !members[w] {
			continue
		}
		if v.Get("state") == "" || kind != "/tasks" {
			if t["state"] == "resolved" {
				continue
			}
		} else if v.Get("state") != t["state"] {
			continue
		}
		a := officers[get(t, "ownerAssignmentId")]
		age := num(t["elapsedSeconds"]) / 86400
		life := "pre_bill"
		if t["claimId"] != nil {
			life = "in_bill"
		}
		if has([]string{"partial", "credit", "reverse"}, get(t, "stage")) {
			life = "post_approval"
		}
		match := true
		for k, x := range map[string]string{"role": get(a, "role"), "officerId": get(a, "officerId"), "claimId": get(t, "claimId"), "stage": get(t, "stage"), "lifecycle": life, "late": get(t, "late")} {
			if v.Get(k) != "" && v.Get(k) != x {
				match = false
			}
		}
		if !match || (v.Get("minDays") != "" && age < num(v.Get("minDays"))) || (v.Get("maxDays") != "" && age >= num(v.Get("maxDays"))) {
			continue
		}
		hits[w] = true
		tasks = append(tasks, t)
		if t["late"] == true {
			late[w] = true
			if t["claimId"] != nil {
				lateClaims[get(t, "claimId")] = true
			}
		}
	}
	if kind == "/tasks" {
		return q.pg(tasks)
	}
	chosen := []M{}
	for _, m := range works {
		if !taskFilter || hits[get(m, "id")] {
			chosen = append(chosen, m)
		}
	}
	if kind == "/works" {
		return q.pg(chosen)
	}
	claims := []M{}
	if kind == "/claims" {
		for _, c := range q.all(claimSQL + "order by c.id") {
			w := list(c["workIds"])[0].(string)
			if members[w] && (!taskFilter || hits[w]) && (v.Get("state") == "" || v.Get("state") == c["phase"]) {
				claims = append(claims, c)
			}
		}
		return q.pg(claims)
	}
	workByID := map[string]M{}
	totals := M{"asOf": q.now, "works": len(chosen), "ongoingWorks": 0, "pendingClaims": 0, "overdueClaims": len(lateClaims), "delayedWorks": len(late), "overdueTasks": 0, "eligibleUnbilled": 0, "unbilledPaise": 0, "provisionalWorks": 0, "provisionalUnbilledPaise": 0, "uncertainWorks": 0, "outstandingPaise": 0, "sources": q.feeds()}
	inc := func(m M, k string, n int) { m[k] = num(m[k]) + n }
	seen := map[string]bool{}
	group := func(dim, key, w, c string, task, over bool) {
		id := dim + "/" + key
		g := counts[id]
		if g == nil {
			g = M{"dimension": dim, "key": key, "works": 0, "claims": 0, "tasks": 0, "overdueTasks": 0}
			counts[id] = g
		}
		if !seen[id+w] {
			inc(g, "works", 1)
			seen[id+w] = true
		}
		if c != "" && !seen[id+c] {
			inc(g, "claims", 1)
			seen[id+c] = true
		}
		if task {
			inc(g, "tasks", 1)
		}
		if over {
			inc(g, "overdueTasks", 1)
		}
	}
	// Derive billing milestones from current phases and net matches. A reversal
	// reopens settlement without erasing approval or physical progress.
	billing := map[string]M{}
	for _, b := range q.all(`select jsonb_build_object(
        'work',c.work_id,
        'submitted',bool_or(c.phase in ('submitted','approved')),
        'approved',bool_or(c.phase='approved'),
        'paid',coalesce(bool_and(coalesce(m.confirmed_net=m.net and not m.disputed,false))
                        filter(where c.phase='approved'),false))
        from claims c left join money_api m on m.claim_id=c.id
        where kw.visible_work(c.work_id) group by c.work_id`) {
		billing[get(b, "work")] = b
	}
	progress := make([]M, 0, len(chosen))
	for _, m := range chosen {
		w := get(m, "id")
		workByID[w] = m
		if m["physicalState"] == "ongoing" {
			inc(totals, "ongoingWorks", 1)
		}
		row := M{}
		for _, key := range []string{"id", "code", "name", "scheme", "blockId", "physicalBps", "freshness"} {
			row[key] = m[key]
		}
		for _, key := range []string{"submitted", "approved", "paid"} {
			row[key] = billing[w][key] == true
		}
		dec := q.calculateProgress(w, row)
		row["eligibility"] = dec["state"]
		progress = append(progress, row)
		if dec["state"] == "eligible_unbilled" {
			inc(totals, "eligibleUnbilled", 1)
			inc(totals, "unbilledPaise", num(dec["grossPaise"]))
		}
		// Provisional value is reported apart from confirmed value and is never counted as unbilled.
		if dec["state"] == "eligible_provisional" {
			inc(totals, "provisionalWorks", 1)
			inc(totals, "provisionalUnbilledPaise", num(dec["grossPaise"]))
		}
		if has([]string{"uncertain", "disputed", "unsupported"}, get(dec, "state")) {
			inc(totals, "uncertainWorks", 1)
		}
	}
	pending := map[string]bool{}
	for _, t := range tasks {
		w := get(t, "workId")
		c := get(t, "claimId")
		m := workByID[w]
		stage := get(t, "stage")
		over := t["late"] == true
		if c != "" {
			pending[c] = true
		}
		if over {
			inc(totals, "overdueTasks", 1)
		}
		n := num(t["elapsedSeconds"]) / 86400
		age := "0-2"
		if n >= 7 {
			age = "7+"
		} else if n >= 3 {
			age = "3-6"
		}
		dims := map[string]string{"stage": stage, "age": age, "block": get(m, "blockId"), "scheme": get(m, "scheme")}
		a := officers[get(t, "ownerAssignmentId")]
		switch get(a, "role") {
		case "os":
			dims["overseer"] = get(a, "officerId")
		case "ae", "aee":
			dims["engineer"] = get(a, "officerId")
		}
		for dim, key := range dims {
			group(dim, key, w, c, true, over)
		}
	}
	totals["pendingClaims"] = len(pending)
	for _, m := range q.all("select jsonb_build_object('w',work_id,'outstanding',greatest(net-confirmed_net,0)) from money_api") {
		if workByID[get(m, "w")] != nil {
			inc(totals, "outstandingPaise", num(m["outstanding"]))
		}
	}
	keys := []string{}
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	groups := []M{}
	for _, k := range keys {
		groups = append(groups, counts[k])
	}
	totals["groups"] = groups
	totals["progress"] = progress
	return totals
}
func (q *req) read() any {
	id := q.id
	v := q.r.URL.Query()
	switch q.path {
	case "/rules":
		return q.pg(q.all(ruleSQL + "order by id"))
	case "/rules/{id}":
		return q.one(ruleSQL+"where id=$1", id)
	case "/calendars":
		return q.pg(q.all(calendarSQL + "order by id"))
	case "/calendars/{id}":
		return q.one(calendarSQL+"where id=$1", id)
	case "/conflicts":
		return q.pg(q.all(conflictSQL+"where ($1='' or work_id::text=$1) and ($2='' or case when resolution is null then 'open' else 'resolved' end=$2) and (kw.visible_work(work_id) or (work_id is null and kw.is_district())) order by id", v.Get("workId"), v.Get("state")))
	case "/conflicts/{conflictId}":
		return q.one(conflictSQL+"where id=$1", id)
	case "/me":
		m := q.one("select jsonb_build_object('displayName',display_name,'officerId',officer_id,'expiresAt',expires_at) from identities i join assignments a on a.id=i.assignment_id join officers o on o.id=a.officer_id where token_hash=$1", q.token)
		m["mode"] = q.Mode
		m["permissions"] = q.perms
		m["assignmentIds"] = []string{q.assignment}
		return m
	case "/catalog":
		m := M{"blocks": q.all("select jsonb_build_object('id',id,'code',code,'en',code) from blocks b where exists(select from works w where w.block_id=b.id and kw.visible_work(w.id)) order by code")}
		m["assignments"] = q.all(`select jsonb_build_object('id',a.id,'displayName',o.display_name,'role',a.role_code)
            from assignments a join officers o on o.id=a.officer_id
            where o.active and a.revoked_at is null and a.valid_during @> now()
            and exists(select from identities i where i.assignment_id=a.id)
            and (kw.is_district() or exists(select from works w where kw.visible_work(w.id)
                and kw.assignment_visible_work(w.id,a.id)))
            order by o.display_name,a.id`)
		for n, sql := range map[string]string{"schemes": "select distinct scheme from works where kw.visible_work(id)", "roles": "select distinct role_code from assignments", "stages": "select distinct stage from tasks", "reasons": "select distinct reason from intervals"} {
			m[n] = q.all(fmt.Sprintf("select jsonb_build_object('id',md5(x)::uuid,'code',x,'en',x) from (%s) t(x) order by x", sql))
		}
		return m
	case "/sources":
		return q.feeds()
	case "/assignments":
		return q.pg(q.all(assignmentSQL + "order by id"))
	case "/assignments/{id}":
		return q.one(assignmentSQL+"where id=$1", id)
	case "/works", "/dashboard", "/tasks", "/claims":
		return q.register(q.path)
	case "/works/{workId}":
		for _, m := range q.works(false) {
			if m["id"] == id {
				return m
			}
		}
		fail(404, "WORK", "Unknown work")
	case "/works/{workId}/agreements":
		sn := q.snapshot(id)
		x := sn["row"].(M)
		bill := "part"
		if x["basis"] == "single" {
			bill = "final"
		}
		return q.pg([]M{{"id": sn["agreementId"], "version": 1, "reference": x["agreement"], "scheme": x["scheme"], "basis": x["basis"], "effectiveFrom": get(sn, "asOf")[:10], "billTypes": []string{bill}, "sanctionRefs": []any{sn["source"]}, "packageBilling": "independent", "items": []M{{"itemId": sn["item"], "code": "01", "unit": x["unit"], "capQty": x["capQty"], "unitRatePaise": x["ratePaise"], "source": sn["source"]}}}})
	case "/works/{workId}/eligibility":
		m := q.one("select result from decisions where work_id=$1 and current", id)
		if get(m, "inputHash") != get(q.calculate(id), "inputHash") {
			fail(409, "REFRESH", "Waiting for reassessment")
		}
		return q.pg([]M{m})
	case "/works/{workId}/tasks":
		return q.pg(q.all(taskSQL+"where work_id=$2 order by entered_at,t.id", q.now, id))
	case "/works/{workId}/claims":
		return q.pg(q.all(claimSQL+"where c.work_id=$1 order by c.id", id))
	case "/works/{workId}/measurements":
		rows := q.all(measurementSQL+"where m.entry->>'workId'=$1 order by m.id", id)
		if len(rows) > 0 {
			x := q.snapshot(id)["row"].(M)
			for _, row := range rows {
				row["currentVerification"] = q.verifiedNow(id, x, d(x["measuredQty"]), get(row, "id"))
			}
		}
		return q.pg(rows)
	case "/works/{workId}/evidence":
		return q.pg(q.all(evidenceSQL+"where work_id=$1 order by id", id))
	case "/works/{workId}/history":
		return q.pg(q.all(eventSQL+"where work_id=$1 order by at_time desc,id", id))
	case "/claims/{claimId}/history":
		return q.pg(q.all(eventSQL+"where claim_id=$1 order by at_time desc,id", id))
	case "/audit":
		return q.pg(q.all(eventSQL+"where ($1='' or work_id::text=$1) and ($2='' or claim_id::text=$2) and ($3='' or actor_ref=$3) and at_time>=coalesce(nullif($4,'')::timestamptz,'-infinity') and at_time<=coalesce(nullif($5,'')::timestamptz,'infinity') and (kw.visible_work(work_id) or (work_id is null and kw.is_district())) order by at_time desc,id", v.Get("workId"), v.Get("claimId"), v.Get("officerId"), v.Get("from"), v.Get("to")))
	case "/claims/{claimId}":
		return q.claim(id)
	case "/tasks/{taskId}":
		return q.task(id)
	case "/jobs/{jobId}":
		return q.one(jobSQL+"where id=$1 and owner_id=$2", id, q.user)
	case "/alerts":
		return q.pg(q.all(alertSQL+"where ($1='' or state=$1) and (recipient=$2 or $3) and kw.visible_work((select t.work_id from task_api t where t.id=alerts.task_id)) order by id", v.Get("state"), q.assignment, q.allowed("audit")))
	case "/artifacts/{artifactId}":
		return q.artifact(id)
	case "/artifacts/{artifactId}/content":
		return q.content(id)
	case "/evidence/{evidenceId}":
		return q.one(evidenceSQL+"where id=$1", id)
	case "/payments":
		a := []M{}
		for _, m := range q.all(moneySQL+"where ($1='' or work_id::text=$1) and ($2='' or claim_id::text=$2) and kw.visible_work(work_id) and work_id in (select id from works where ($3='' or block_id::text=$3) and ($4='' or scheme=$4)) order by id", v.Get("workId"), v.Get("claimId"), v.Get("blockId"), v.Get("scheme")) {
			if v.Get("state") == "" || v.Get("state") == m["state"] {
				a = append(a, m)
			}
		}
		return q.pg(a)
	case "/claims/{claimId}/settlement":
		return q.settlement(id)
	case "/claims/{claimId}/receipt":
		m := q.settlement(id)
		return M{"number": "TEST-" + id, "claimId": id, "asOf": q.now, "netPaise": m["netPaise"], "confirmedNetPaise": num(m["confirmedPaise"]) - num(m["reversedPaise"]), "balancePaise": m["outstandingPaise"], "state": m["state"], "official": false}
	case "/claims/{claimId}/transactions", "/payments/unmatched":
		return q.pg(q.all(`select jsonb_strip_nulls(jsonb_build_object('id',l.id,'kind',kind,'amountPaise',amount,
        'remainingPaise',case when $1='' then amount-coalesce((select sum(m.amount) from matches m where m.event_id=l.id),0) end,
        'allocatedPaise',case when $1<>'' then (select sum(m.amount) from matches m join settlements s on s.id=m.settlement_id where m.event_id=l.id and s.claim_id::text=$1) end,
        'externalRef',event_ref,'originalId',original,'at',at_time,'status',case when $1='' then 'unmatched' else 'matched' end)) from ledger l where (($1='' and kw.is_district() and amount>coalesce((select sum(m.amount) from matches m where m.event_id=l.id),0)) or ($1<>'' and exists(select from matches m join settlements s on s.id=m.settlement_id where m.event_id=l.id and s.claim_id::text=$1))) and at_time>=coalesce(nullif($2,'')::timestamptz,'-infinity') and at_time<=coalesce(nullif($3,'')::timestamptz,'infinity') order by at_time,l.id`, id, v.Get("from"), v.Get("to")))
	case "/mappings":
		return q.pg(q.all(mappingSQL + "order by mapping_key,profile_version"))
	case "/connectors":
		return q.pg(q.all(connectorSQL + "order by name"))
	case "/imports":
		return q.pg(q.all(importSQL + " where artifact_id is not null and kw.is_district() order by created_at desc,id"))
	case "/imports/{importId}":
		return q.one(importSQL+" where id=$1 and artifact_id is not null and kw.is_district()", id)
	case "/imports/{importId}/issues":
		return q.pg(q.all("select jsonb_array_elements(issues) from batches where id=$1 and kw.is_district()", id))
	case "/mobile/changes":
		n := 0
		if v.Get("since") != "" {
			n = num(v.Get("since"))
		}
		input(n >= 0, "Invalid cursor")
		a := q.all("select jsonb_build_object('seq',seq,'kind',kind,'entityId',entity_id,'workId',work_id) from changes where seq>$1 and kw.visible_work(work_id) order by seq limit 101", n)
		more := len(a) > 100
		if more {
			a = a[:100]
		}
		if len(a) > 0 {
			n = num(a[len(a)-1]["seq"])
		}
		return M{"cursor": n, "changes": a, "hasMore": more}
	case "/visits/{planId}", "/interventions/{impactId}":
		return q.one("select result from plans where id=$1 and owner_id=$2 and kind=$3", id, q.user, strings.Split(q.path, "/")[1])
	}
	panic("unregistered read")
}
