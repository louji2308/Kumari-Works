package service

import (
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Work-level authorisation. Every record that belongs to a work is checked against the caller's
// assignment scope (kw.visible_work in db/003_scope.sql). A record outside the scope answers 404, the
// same as a missing record, so that the API does not reveal which identifiers exist.

// pathKinds maps route parameters to the kind of record they identify.
var pathKinds = map[string]string{
	"workId": "work", "claimId": "claim", "taskId": "task", "evidenceId": "evidence",
	"measurementId": "measurement", "artifactId": "artifact", "settlementId": "settlement",
	"alertId": "alert", "conflictId": "conflict",
}

// workOf returns the work that owns a record, or "" when the record is not work-specific.
// Unknown identifiers return "" and fall through to the handler's own not-found response.
func (q *req) workOf(kind, id string) string {
	if kind != "work" {
		_, e := uuid.Parse(id)
		input(e == nil, "UUID expected")
	}
	switch kind {
	case "work":
		return id
	case "claim":
		return q.str("select coalesce((select work_id::text from claims where id=$1::uuid),'')", id)
	case "task":
		return q.str("select coalesce((select work_id::text from task_api where id=$1::uuid),'')", id)
	case "evidence":
		return q.str("select coalesce((select work_id::text from evidence where id=$1::uuid),'')", id)
	case "measurement":
		return q.str("select coalesce((select entry->>'workId' from measurements where id=$1::uuid),'')", id)
	case "artifact":
		return q.str(`select coalesce((select work_id::text from evidence where artifact_id=$1::uuid order by version desc limit 1),
			(select case when metadata->>'workId' ~* '^[0-9a-f-]{36}$' then metadata->>'workId' end from artifacts where id=$1::uuid),'')`, id)
	case "settlement":
		return q.str("select coalesce((select c.work_id::text from settlements s join claims c on c.id=s.claim_id where s.id=$1::uuid),'')", id)
	case "alert":
		return q.str("select coalesce((select t.work_id::text from alerts a join task_api t on t.id=a.task_id where a.id=$1::uuid),'')", id)
	case "conflict":
		return q.str("select coalesce((select work_id::text from conflicts where id=$1::uuid),'')", id)
	}
	return ""
}

// inScope reports whether the caller's assignment may see the work.
func (q *req) inScope(work string) bool {
	var ok bool
	check(q.scan("select kw.visible_work($1::uuid)", work).Scan(&ok))
	return ok
}

// requireWork hides a work outside the caller's scope. An empty work means no work is involved.
func (q *req) requireWork(work string) {
	if work != "" && !q.inScope(work) {
		fail(404, "NOT_FOUND", "Record not found")
	}
}

// scopePath checks every work-specific route parameter in the request path.
func (q *req) scopePath(r *http.Request, path string) {
	for _, part := range strings.Split(path, "/") {
		if !strings.HasPrefix(part, "{") {
			continue
		}
		name := strings.Trim(part, "{}")
		if kind, ok := pathKinds[name]; ok {
			q.requireWork(q.workOf(kind, r.PathValue(name)))
		}
	}
}

// workID validates a work identifier from a request body and checks the caller may use it.
func (q *req) workID(id string) string {
	_, e := uuid.Parse(id)
	input(e == nil, "UUID expected")
	q.requireWork(id)
	return id
}

// workArg reads a work identifier from a body field.
func (q *req) workArg(m M, key string) string { return q.workID(get(m, key)) }

// A delegation may narrow each dimension independently. The request schema
// requires both arrays, so an empty selection means inherit that dimension.
func (q *req) actingScope(b M, start, end time.Time) (M, any) {
	bases := q.all(`select jsonb_build_object('scope',scope,'limit',limit_paise)
		from assignments where officer_id=$1 and role_code=$2 and not acting
		and revoked_at is null and valid_during @> tstzrange($3,$4)`,
		b["officerId"], b["role"], start, end)
	require(len(bases) == 1, "Select one base duty covering this entire order")
	base := bases[0]
	scope := base["scope"].(M)
	district := scope["district"] == true
	require(district || scope["blockIds"] != nil || scope["schemes"] != nil, "Base duty has no work scope")
	for _, key := range []string{"blockIds", "schemes"} {
		requested := list(b[key])
		if len(requested) == 0 {
			continue
		}
		if !district && scope[key] != nil {
			allowed := map[any]bool{}
			for _, value := range list(scope[key]) {
				allowed[value] = true
			}
			for _, value := range requested {
				require(allowed[value], "Order exceeds base duty scope")
			}
		}
		delete(scope, "district")
		scope[key] = requested
	}
	limit := base["limit"]
	if b["limitPaise"] != nil {
		require(limit == nil || num(b["limitPaise"]) <= num(limit), "Order exceeds base duty limit")
		limit = b["limitPaise"]
	}
	return scope, limit
}

// A NULL limit is unrestricted. An explicit zero must reject positive amounts.
func (q *req) requireLimit(amount int) {
	var allowed bool
	check(q.scan("select limit_paise is null or limit_paise >= $2 from assignments where id=$1", q.assignment, amount).Scan(&allowed))
	if !allowed {
		fail(403, "LIMIT", "Amount exceeds assignment authority")
	}
}
