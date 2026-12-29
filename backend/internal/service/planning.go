package service

import (
	"sort"
	"time"
)

func (q *req) planning() any {
	b := q.body
	id := uid()
	expires := q.now.Add(15 * time.Minute)
	var m M
	kind := "visits"
	if action(q.path) == "publish" {
		plan := q.one("select result from plans where owner_id=$1 and kind='visits' and id=$2 and expires_at>$3", q.user, q.id, q.now)
		q.lock(plan)
		require(plan["hypothetical"] == false && plan["solverStatus"] == "feasible" && num(plan["version"]) == 1, "Plan must be feasible, current and unpublished")
		if q.str("select inputs->>'digest' from plans where id=$1", q.id) != q.planHash() {
			fail(409, "STALE_PLAN", "Refresh task list")
		}
		for _, x := range list(plan["visits"]) {
			v := x.(M)
			start, _ := time.Parse(time.RFC3339, get(v, "arrival"))
			require(start.After(q.now), "Visit already in past")
			q.audit(get(v, "workId"), "", q.id, "VisitScheduled", v)
		}
		q.exec("update plans set result=result||'{\"version\":2}'::jsonb where id=$1", q.id)
		return q.job("publish", []string{q.id})
	}
	tasks := []M{}
	seen := map[string]bool{}
	for _, tid := range list(b["taskIds"]) {
		t := q.task(tid.(string))
		require(t["state"] != "resolved", "Already resolved")
		input(!seen[tid.(string)], "Duplicate task")
		seen[tid.(string)] = true
		tasks = append(tasks, t)
	}
	if action(q.path) == "preview" && q.path == "/interventions/preview" {
		kind = "interventions"
		works, ready := []string{}, []string{}
		remain := []M{}
		baseline, projected, potential := 0, 0, 0
		input(b["planId"] == nil, "Preview task blockers separately from visit capacity")
		codes := map[string]bool{}
		for _, v := range list(b["resolveBlockerCodes"]) {
			codes[v.(string)] = true
		}
		for _, t := range tasks {
			w := get(t, "workId")
			if !has(works, w) {
				works = append(works, w)
			}
			due, _ := time.Parse(time.RFC3339, get(t, "dueAt"))
			late := !due.After(q.now.Add(time.Duration(num(b["horizonHours"])) * time.Hour))
			if late {
				baseline++
			}
			dec := q.calculate(w)
			blocks := list(dec["blockers"])
			clears := len(blocks) > 0 && t["state"] == "open" && t["claimId"] == nil
			for _, v := range blocks {
				x := v.(M)
				if !codes[get(x, "code")] || has([]string{"unsupported", "disputed", "uncertain", "revision_required"}, get(x, "code")) {
					remain = append(remain, x)
					clears = false
				}
			}
			if clears {
				if !has(ready, w) {
					line := list(dec["lines"])[0].(M)
					free := d(line["verifiedQty"]).Sub(d(line["coveredQty"])).Sub(d(line["reservedQty"]))
					if free.IsPositive() {
						potential += gross(free, num(line["ratePaise"]))
					}
					ready = append(ready, w)
				}
			} else if late {
				projected++
			}
		}
		m = M{"id": id, "version": 1, "affectedWorkIds": works, "actionableWorkIds": ready, "remaining": remain, "potentialPaise": potential, "baselineLate": baseline, "projectedLate": projected, "expiresAt": expires}
	} else {
		sort.SliceStable(tasks, func(i, j int) bool { return get(tasks[i], "dueAt") < get(tasks[j], "dueAt") })
		win := b["availability"].(M)
		at, _ := time.Parse(time.RFC3339, get(win, "start"))
		end, _ := time.Parse(time.RFC3339, get(win, "end"))
		input(end.After(at), "Invalid time window")
		travel := 15 * time.Minute
		visits, skip := []M{}, []M{}
		unavailable := map[any]bool{}
		for _, v := range list(b["unavailableWorkIds"]) {
			unavailable[v] = true
		}
		ass := list(b["assignmentIds"])
		input(len(ass) == 1, "One officer per route")
		for _, t := range tasks {
			arrive := at.Add(travel)
			dep := arrive.Add(30 * time.Minute)
			if t["ownerAssignmentId"] != ass[0] || t["state"] != "open" || !has([]string{"check", "inspection"}, get(t, "stage")) || unavailable[t["workId"]] || dep.Add(travel).After(end) {
				skip = append(skip, M{"code": "constraint", "reason": "Check readiness, access or available time", "action": "Review " + get(t, "id"), "sourceRefs": []M{}})
				continue
			}
			visits = append(visits, M{"workId": t["workId"], "assignmentId": ass[0], "arrival": arrive, "departure": dep, "travelSeconds": 900})
			at = dep
		}
		status := "infeasible"
		if len(visits) > 0 {
			at = at.Add(travel)
			status = "feasible"
		}
		m = M{"id": id, "version": 1, "inputHash": hash(bytesOf(b)), "expiresAt": expires, "hypothetical": len(list(b["hypotheticalReportIds"])) > 0, "visits": visits, "returnAt": at, "skipped": skip, "solverStatus": status}
	}
	q.exec("insert into plans(id,kind,owner_id,inputs,result,expires_at) values($1,$2,$3,$4,$5,$6)", id, kind, q.user, M{"request": b, "digest": q.planHash()}, m, expires)
	return m
}
func (q *req) planHash() string {
	return q.str("select coalesce(string_agg(id::text||'/'||version::text,',' order by id),'') from tasks where exited_at is null")
}
