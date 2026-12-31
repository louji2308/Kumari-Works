package service

import (
	"strings"
	"time"
)

func action(path string) string { return path[strings.LastIndex(path, "/")+1:] }
func (q *req) owner(role string) string {
	return q.str("select id::text from assignments where role_code=$1 and revoked_at is null and valid_during @> now() order by acting,id limit 1", role)
}
func (q *req) requireDestination(work, assignment string) {
	var eligible bool
	check(q.scan(`select kw.assignment_visible_work($1, $2)
		and exists(select from identities where assignment_id=$2)`, work, assignment).Scan(&eligible))
	require(eligible, "Choose an active assignment with access to this work")
}

func (q *req) setStage(w, c, stage, summary string) {
	key := w
	if c != "" {
		key = c
	}
	ob := q.str("insert into obligations(work_id,scope_key,kind,state,summary) values($1,$2,'workflow',$3,$4) on conflict(work_id,scope_key,kind) do update set state=excluded.state,summary=excluded.summary returning id::text", w, key, stage, summary)
	old := q.all("select jsonb_build_object('stage',stage,'id',id) from tasks where obligation_id=$1 and exited_at is null", ob)
	if len(old) > 0 && old[0]["stage"] == stage {
		return
	}
	q.exec("update alerts a set state='resolved',version=a.version+1 from tasks t where t.id=a.task_id and t.obligation_id=$1 and a.state not in ('resolved','suppressed')", ob)
	q.exec("update tasks set exited_at=$2,state='resolved',version=version+1 where obligation_id=$1 and exited_at is null", ob, q.now)
	if stage == "" {
		return
	}
	role := map[string]string{"draft": "prep", "fix": "prep", "quality": "qc", "check": "aee", "measure": "ae", "inspection": "aee", "review": "review", "approve": "bdo", "change": "pd", "sync": "data", "credit": "acc", "partial": "acc", "reverse": "acc"}[stage]
	due := q.stageDue(w, stage)
	owner := q.str(`select id::text from assignments
		where role_code=$1 and kw.assignment_visible_work($2, id)
		order by acting, (scope->>'district')::boolean desc nulls last, id limit 1`, role, w)
	id := q.str("insert into tasks(obligation_id,claim_id,stage,state,owner,entered_at,due_at,action) values($1,nullif($2,'')::uuid,$3,'open',$4,$5,$6,$7) returning id::text", ob, c, stage, owner, q.now, due, summary)
	q.audit(w, c, id, "TaskEntered", M{"reason": stage + " / " + summary})
}
func (q *req) claimCommand() any {
	b := q.body
	verb := action(q.path)
	id := q.id
	if verb == "claims" {
		ids := list(b["decisionIds"])
		input(len(ids) == 1, "This profile covers one work per claim")
		w := q.str("select work_id::text from decisions where id=$1", ids[0])
		q.requireWork(w)
		q.requireAuthoritative()
		dec := q.evaluate(w)
		require(dec["id"] == ids[0] && dec["state"] == "eligible_unbilled" && dec["billType"] == b["billType"], "Refresh eligibility")
		xs := list(b["lines"])
		input(len(xs) == 1, "One BOQ item per claim in this profile")
		line := xs[0].(M)
		cover := list(dec["lines"])[0].(M)
		qty := d(line["qty"])
		require(line["lotId"] == cover["lotId"] && qty.IsPositive() && qty.LessThanOrEqual(d(cover["freeQty"])), "Lot or quantity unavailable")
		if b["billType"] == "final" {
			require(qty.Equal(d(cover["freeQty"])), "Final claim must cover full remainder")
		}
		cost := gross(qty, num(cover["ratePaise"]))
		require(cost > 0, "Review zero value")
		q.requireLimit(cost)
		q.verifyEvidence(w, b["evidenceIds"])
		id = q.str("insert into claims(work_id,creator,bill_type,payee_ref,phase,gross) values($1,$2,$3,$4,'draft',$5) returning id::text", w, q.user, b["billType"], b["payeeRef"], cost)
		q.exec("insert into allocations values($1,$2,$3::text::numeric,'held')", id, line["lotId"], line["qty"])
		q.exec("insert into claim_revisions values($1,1,$2,$3)", id, b, q.now)
		q.setStage(w, id, "draft", "Submit reserved claim")
		q.evaluate(w)
		q.audit(w, id, id, "DraftReserved", b)
		return q.claim(id)
	}
	m := q.claim(id)
	q.lock(m)
	w := list(m["workIds"])[0].(string)
	task := q.one("select jsonb_build_object('stage',stage,'id',id,'owner',owner,'state',state) from tasks where claim_id=$1 and exited_at is null", id)
	stage := get(task, "stage")
	phase := get(m, "phase")
	if verb != "reject" {
		require(task["owner"] == q.assignment, "Wrong custodian")
	}
	require(task["state"] == "open", "Task not open")
	if verb != "cancel" && verb != "reject" {
		q.requireAuthoritative()
		q.requireLimit(num(m["grossPaise"]))
		current := q.calculate(w)
		require(has([]string{"eligible_unbilled", "reserved"}, get(current, "state")), "Review source or coverage before continuing")
	}
	switch verb {
	case "submit":
		require(phase == "draft" && stage == "draft", "Draft required")
		phase = "submitted"
		q.setStage(w, id, "inspection", "Record independent field inspection")
	case "revise":
		require(phase == "returned" && stage == "fix", "Return required")
		require(sameScope(b, m) && b["payeeRef"] == m["payeeRef"] && b["billType"] == m["billType"], "Cancel and recreate for changed scope")
		q.verifyEvidence(w, b["evidenceIds"])
		q.exec("insert into claim_revisions values($1,$2,$3,$4)", id, num(m["revision"])+1, b, q.now)
		q.exec("update claims set revision=revision+1 where id=$1", id)
		phase = "draft"
		q.setStage(w, id, "draft", "Resubmit corrected claim")
	case "cancel", "reject":
		if verb == "cancel" {
			require(phase == "draft" || phase == "returned", "Cannot cancel")
			phase = "cancelled"
		} else {
			require(phase == "submitted" && stage == "approve" && task["owner"] == q.assignment, "Approval required")
			phase = "rejected"
		}
		q.exec("update allocations set state='released' where claim_id=$1 and state='held'", id)
		q.setStage(w, id, "", "")
	case "approve":
		require(phase == "submitted" && stage == "approve" && b["taskId"] == task["id"], "Approval not due")
		require(q.user != q.str("select creator::text from claims where id=$1", id), "Creator cannot approve")
		q.verifyEvidence(w, b["evidenceIds"])
		phase = "approved"
		q.exec("update claims set net=gross,claim_no='DEMO-'||id::text where id=$1", id)
		q.exec("update allocations set state='converted' where claim_id=$1", id)
		q.exec("insert into settlements(claim_id,net) select id,net from claims where id=$1", id)
		q.setStage(w, id, "credit", "Await confirmed net credit")
	default:
		fail(404, "COMMAND", "Unknown claim action")
	}
	q.exec("update claims set phase=$2,version=version+1 where id=$1", id, phase)
	q.audit(w, id, id, "Claim/"+verb, b)
	q.evaluate(w)
	return q.claim(id)
}
func (q *req) taskCommand() any {
	id := q.id
	b := q.body
	verb := action(q.path)
	if verb == "follow-ups" {
		due, _ := time.Parse(time.RFC3339, get(b, "dueAt"))
		input(due.After(q.now), "Future date required")
		work := q.workArg(b, "workId")
		q.requireDestination(work, get(b, "assignmentId"))
		ob := q.str("insert into obligations(work_id,scope_key,kind,state) values($1,$2,'followup','open') returning id::text", work, uid())
		id = q.str("insert into tasks(obligation_id,stage,state,owner,entered_at,due_at,action,local_task) values($1,'review','open',$2,$3,$4,$5,true) returning id::text", ob, b["assignmentId"], q.now, due, b["note"])
		q.audit(get(b, "workId"), "", id, "FollowUpCreated", b)
		return q.task(id)
	}
	t := q.task(id)
	q.lock(t)
	w, c := get(t, "workId"), get(t, "claimId")
	stage := get(t, "stage")
	require(t["state"] != "resolved", "Task already resolved")
	switch verb {
	case "acknowledge":
		require(t["recipientId"] == q.assignment && t["state"] == "in_transit", "Receipt not due")
	case "transfer", "escalations", "reminders", "notes":
	default:
		require(t["ownerAssignmentId"] == q.assignment, "Wrong custodian")
	}
	if !has([]string{"acknowledge", "notes", "transfer", "resume", "reminders", "escalations"}, verb) {
		require(t["state"] == "open", "Task not open")
	}
	q.exec("update tasks set version=version+1 where id=$1", id)
	q.audit(w, c, id, "Task/"+verb, b)
	switch verb {
	case "inspect", "scrutinise", "return":
		require(c != "", "Claim stage required")
		if verb == "inspect" {
			require(stage == "inspection", "Wrong stage")
			q.verifyEvidence(w, b["evidenceIds"])
			if b["accepted"] == true {
				q.setStage(w, c, "review", "Check bill and evidence")
				break
			}
		}
		if verb != "inspect" {
			require(stage == "review" && num(q.claim(c)["revision"]) == num(b["revision"]), "Wrong stage or revision")
			if verb == "scrutinise" {
				q.verifyEvidence(w, b["evidenceIds"])
				q.setStage(w, c, "approve", "Approve or reject")
				break
			}
		}
		q.exec("update claims set phase='returned',version=version+1 where id=$1", c)
		q.setStage(w, c, "fix", "Correct cited defects")
	case "hold":
		due, _ := time.Parse(time.RFC3339, get(b, "reviewAt"))
		input(due.After(q.now), "Review date must be in future")
		q.exec("update tasks set state='held' where id=$1", id)
		q.exec("insert into intervals(task_id,kind,reason,assignment_id,period,review_at) values($1,'hold',$2,$3,tstzrange($4,null),$5)", id, b["reasonCode"], q.assignment, q.now, due)
	case "resume":
		require(t["state"] == "held", "Task not held")
		q.exec("update intervals set period=tstzrange(lower(period),$2) where task_id=$1 and upper_inf(period)", id, q.now)
		q.exec("update tasks set state='open' where id=$1", id)
	case "dispatch", "transfer":
		dest := get(b, "assignmentId")
		if verb == "dispatch" {
			dest = get(b, "destinationAssignmentId")
		}
		q.requireDestination(w, dest)
		require(dest != get(t, "ownerAssignmentId") && q.str("select count(*)::text from assignments a join tasks t on t.id=$2 join assignments old on old.id=t.owner where a.id=$1 and old.role_code=a.role_code", dest, id) == "1", "Choose a different officer with the same valid duty")
		if verb == "dispatch" {
			q.exec("update tasks set state='in_transit',recipient=$2 where id=$1", id, dest)
		} else {
			q.exec("update tasks set owner=$2,recipient=null,state=case when state='in_transit' then 'open' else state end where id=$1", id, dest)
		}
	case "acknowledge":
		q.exec("update tasks set owner=recipient,state='open',recipient=null where id=$1", id)
	case "resolve":
		require(q.exec("update tasks set state='resolved',exited_at=$2 where id=$1 and local_task", id, q.now) == 1, "Only local follow-ups can be resolved manually")
		q.exec("update alerts set state='resolved',version=version+1 where task_id=$1", id)
	case "notes":
	case "reminders", "escalations":
		dest := get(t, "ownerAssignmentId")
		if verb == "escalations" {
			dest = get(b, "assignmentId")
			q.requireDestination(w, dest)
		}
		q.alert(id, dest, 0, q.now, get(b, "note"), q.key)
		return q.job(verb, []string{id})
	default:
		fail(422, "STAGE", "No matching stage in this profile")
	}
	return q.task(id)
}
func (q *req) moneyCommand() any {
	b := q.body
	if q.path == "/test/events" {
		c := get(b, "claimId")
		q.requireWork(q.workOf("claim", c))
		payee := q.str("select payee_ref from claims where id=$1 and phase='approved'", c)
		id := q.str("insert into ledger(source_id,event_ref,kind,payee_ref,amount,original,at_time) values($1,$2,$3,$4,$5,$6,$7) returning id::text", q.sourceID(), b["reference"], b["kind"], payee, num(b["amountPaise"]), b["originalId"], q.now)
		q.audit(q.str("select work_id::text from claims where id=$1", c), c, id, "LedgerObserved", b)
		return q.job("ledger", []string{id})
	}
	c := q.str("select claim_id::text from settlements where id=$1 for update", q.id)
	m := q.settlement(c)
	q.lock(m)
	w := q.str("select work_id::text from claims where id=$1", c)
	q.verifyEvidence(w, []any{b["evidenceId"]})
	q.requireLimit(num(b["amountPaise"]))
	q.exec("insert into matches(settlement_id,event_id,amount,reason) values($1,$2,$3,$4)", q.id, b["eventId"], num(b["amountPaise"]), b["reason"])
	out := q.settlement(c)
	stage := "partial"
	if out["state"] == "settled" {
		stage = ""
	} else if out["state"] == "reopened" {
		stage = "reverse"
	}
	q.setStage(w, c, stage, "Review vendor balance")
	q.audit(w, c, q.id, "CreditMatched", b)
	return out
}
func (q *req) command() any {
	b := q.body
	switch q.path {
	case "/rules", "/rules/{id}/review", "/calendars", "/assignments", "/assignments/{id}/revoke", "/conflicts/{conflictId}/resolve":
		return q.registry()
	case "/session/logout":
		q.exec("update identities set expires_at=now() where token_hash=$1", q.token)
		q.exec("delete from devices where officer_id=$1", q.user)
		return M{"ended": true}
	case "/mobile/devices":
		id := q.str("insert into devices(officer_id,installation,token) values($1,$2,$3) on conflict(officer_id,installation) do update set token=excluded.token,updated_at=now() returning id::text", q.user, b["installation"], b["pushToken"])
		return M{"id": id}
	case "/mobile/devices/{deviceId}/revoke":
		require(q.exec("delete from devices where id=$1 and officer_id=$2", q.id, q.user) == 1, "Unknown device")
		return M{"revoked": true}
	case "/test/clock":
		q.exec("update runtime set offset_days=offset_days+$1", num(b["days"]))
		q.clock()
		q.tick()
		return q.job("clock", nil)
	case "/test/events", "/payments/{settlementId}/matches":
		return q.moneyCommand()
	case "/test/batch", "/sources/{sourceId}/sync", "/imports", "/imports/{importId}/commit":
		return q.sourceCommand()
	case "/mappings", "/mappings/{mappingId}/review":
		return q.mappingCommand()
	case "/connectors", "/connectors/{connectorId}/update", "/connectors/{connectorId}/run":
		return q.connectorCommand()
	case "/works/{workId}/evaluations":
		return q.job("evaluate", []string{get(q.evaluate(q.id), "id")})
	case "/eligibility/preview":
		a := []M{}
		for _, w := range list(b["workIds"]) {
			q.workID(w.(string))
			m := q.calculate(w.(string))
			m["id"] = uid()
			m["version"] = 1
			m["evaluatedAt"] = q.now
			if b["billType"] == nil || m["billType"] == b["billType"] {
				a = append(a, m)
			}
		}
		return a
	case "/exports":
		return q.export()
	}
	switch strings.Split(q.path, "/")[1] {
	case "claims":
		return q.claimCommand()
	case "tasks":
		return q.taskCommand()
	case "alerts":
		return q.alertCommand()
	case "artifacts", "measurements", "evidence":
		return q.documents()
	case "visits", "interventions":
		return q.planning()
	}
	panic("unregistered command")
}

func sameScope(b, m M) bool {
	a, x := list(b["lines"]), list(m["lines"])
	if len(a) != 1 || len(x) != 1 {
		return false
	}
	newLine, oldLine := a[0].(M), x[0].(M)
	return newLine["lotId"] == oldLine["lotId"] && d(newLine["qty"]).Equal(d(oldLine["qty"]))
}
