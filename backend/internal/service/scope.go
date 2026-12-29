package service

import (
	"encoding/json"
	"net/http"
	"strings"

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

// actingScope sets the scope of an additional-charge order. An order can narrow reach with blockIds or
// schemes. Without them it inherits the scope of the officer's base assignment for the same role.
// District reach is never granted by an order alone.
func (q *req) actingScope(b M) M {
	out := M{}
	if ids, ok := b["blockIds"].([]any); ok {
		out["blockIds"] = []string{}
		for _, v := range ids {
			s, ok := v.(string)
			input(ok, "blockIds must be work block identifiers")
			_, e := uuid.Parse(s)
			input(e == nil, "blockIds must be UUIDs")
			out["blockIds"] = append(out["blockIds"].([]string), s)
		}
	}
	if sc, ok := b["schemes"].([]any); ok {
		out["schemes"] = []string{}
		for _, v := range sc {
			s, ok := v.(string)
			input(ok && s != "", "schemes must be scheme codes")
			out["schemes"] = append(out["schemes"].([]string), s)
		}
	}
	if len(out) > 0 {
		return out
	}
	base := q.str("select coalesce((select scope::text from assignments where officer_id=$1 and role_code=$2 and revoked_at is null and not acting order by id limit 1),'{}')", b["officerId"], b["role"])
	var inherited M
	check(json.Unmarshal([]byte(base), &inherited))
	return inherited
}
