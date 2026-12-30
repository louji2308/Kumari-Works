package service

import (
	"fmt"
	"time"
)

const ruleSQL = `select jsonb_strip_nulls(jsonb_build_object('id',id,'version',version,'status',state,'spec',spec,'reviewerId',reviewer)) from rule_versions `
const calendarSQL = `select schedule||jsonb_build_object('id',id,'version',version) from calendars `
const conflictSQL = `select jsonb_build_object('id',id,'version',version,'workId',work_id,'kind',field_key,'references',refs,'reason','Review disputed values before billing','state',case when resolution is null then 'open' else 'resolved' end) from conflicts `

func (q *req) registry() any {
	b, id := q.body, q.id
	switch q.path {
	case "/calendars":
		lo, e := time.Parse("15:04", get(b, "opens"))
		hi, e2 := time.Parse("15:04", get(b, "closes"))
		input(e == nil && e2 == nil && lo.Before(hi) && len(list(b["weekdays"])) > 0, "Use HH:MM working hours and active weekdays")
		return q.one("insert into calendars(order_ref,schedule) values($1,$2) returning schedule||jsonb_build_object('id',id,'version',version)", b["orderRef"], b)
	case "/rules":
		src := get(b, "sourceArtifactId")
		require(q.str("select count(*)::text from artifacts where id=$1 and state='clean' and metadata->>'kind'='policy' and uploader=$2", src, q.user) == "1", "Upload the policy document first")
		if b["effectiveTo"] != nil {
			input(get(b, "effectiveFrom") < get(b, "effectiveTo"), "Use a nonempty effective range")
		}
		if b["estimateBelowPaise"] != nil {
			input(num(b["estimateBelowPaise"]) > num(b["estimateFromPaise"]), "Empty estimate band")
		}
		for _, s := range list(b["route"]) {
			r := s.(M)
			q.str("select id::text from calendars where id=$1", r["calendarId"])
			input(num(r["targetMinutes"]) > 0, "Positive target required")
		}
		for _, m := range list(b["milestones"]) {
			r := m.(M)
			if r["trigger"] == "progress_bps" {
				input(num(r["value"]) >= 0 && num(r["value"]) <= 10000, "Invalid trigger")
			}
		}
		key := fmt.Sprint(b["scheme"], "/", b["basis"], "/", b["billType"], "/", b["estimateFromPaise"])
		id = q.str("insert into rule_versions(rule_key,version,spec,source_doc,author,state,valid_during) values($1,1,$2,$3,$4,'draft',daterange($5::text::date,nullif($6,'')::date)) returning id::text", key+"/"+uid(), b, src, q.user, b["effectiveFrom"], get(b, "effectiveTo"))
		return q.one(ruleSQL+"where id=$1", id)
	case "/rules/{id}/review":
		r := q.one(ruleSQL+"where id=$1", id)
		q.lock(r)
		spec := r["spec"].(M)
		state := map[string]string{"publish": "published", "reject": "rejected", "retire": "retired"}[get(b, "decision")]
		require((state == "retired" && r["status"] == "published") || (state != "retired" && r["status"] == "draft"), "Invalid rule transition")
		if state == "published" {
			require(q.str(`select count(*)::text from rule_versions a,rule_versions b where a.id=$1 and b.state='published' and a.valid_during && b.valid_during and a.spec->>'scheme'=b.spec->>'scheme' and a.spec->>'basis'=b.spec->>'basis' and a.spec->>'billType'=b.spec->>'billType' and int8range((a.spec->>'estimateFromPaise')::bigint,(a.spec->>'estimateBelowPaise')::bigint) && int8range((b.spec->>'estimateFromPaise')::bigint,(b.spec->>'estimateBelowPaise')::bigint)`, id) == "0", "Overlapping published rules")
		}
		require(q.exec("update rule_versions set reviewer=$2,state=$3,version=version+1 where id=$1 and author<>$2", id, q.user, state) == 1, "Independent reviewer required")
		q.audit("", "", id, "PolicyReview", b)
		// Only pre-bill decisions use a newly published rule. Active revisions are pinned.
		for _, w := range q.all("select jsonb_build_object('id',id) from works where scheme=$1", spec["scheme"]) {
			q.evaluate(get(w, "id"))
		}
		return q.one(ruleSQL+"where id=$1", id)
	case "/conflicts/{conflictId}/resolve":
		m := q.one(conflictSQL+"where id=$1", id)
		q.lock(m)
		w := get(m, "workId")
		require(m["state"] == "open" && hash(bytesOf(b["chosen"])) == hash(bytesOf(q.snapshot(w)["source"])), "Approve only the current authoritative source after correction")
		require(q.str("select status from sources where code='register'") == "current", "Successfully refresh first")
		q.exec("update conflicts set resolution=$2,version=version+1 where id=$1", id, b)
		q.audit(w, "", id, "ConflictResolved", b)
		q.evaluate(w)
		return q.one(conflictSQL+"where id=$1", id)
	case "/assignments":
		require(b["acting"] == true, "Only additional charge orders can be recorded")
		input(get(b, "orderRef") != "IDENTITY" && get(b, "orderRef") != "LOCAL-ONLY", "Order reference is reserved")
		require(q.str("select exists(select from officers where id=$1 and synthetic)::text", b["officerId"]) == "true",
			"Use identity administration for managed officers")
		if b["endsAt"] == nil {
			fail(422, "ORDER", "Specify end of acting duty")
		}
		lo, _ := time.Parse(time.RFC3339, get(b, "startsAt"))
		hi, _ := time.Parse(time.RFC3339, get(b, "endsAt"))
		input(hi.After(lo), "Invalid dates")
		scope, limit := q.actingScope(b, lo, hi)
		id = q.str("insert into assignments(officer_id,role_code,valid_during,order_ref,scope,limit_paise,acting) values($1,$2,tstzrange($3,$4),$5,$6,$7,true) returning id::text", b["officerId"], b["role"], lo, hi, b["orderRef"], scope, limit)
		return q.one(assignmentSQL+"where id=$1", id)
	case "/assignments/{id}/revoke":
		m := q.one(assignmentSQL+"where id=$1", id)
		q.lock(m)
		require(q.exec("update assignments set revoked_at=now(),version=version+1 where id=$1 and acting and revoked_at is null and not exists(select from identities where assignment_id=$1) and not exists(select from tasks where (owner=$1 or recipient=$1) and exited_at is null)", id) == 1, "Reassign open duties or use identity administration")
		return q.one(assignmentSQL+"where id=$1", id)
	}
	panic("unknown registry operation")
}
func (q *req) policy(w string) M {
	matches := q.all(`select jsonb_build_object('id',r.id,'spec',r.spec) from rule_versions r join works w on w.scheme=r.spec->>'scheme' join source_snapshots s on s.work_id=w.id where w.id=$1 and r.state='published' and r.valid_during @> ($2::timestamptz at time zone 'Asia/Kolkata')::date and r.spec->>'basis'=s.row_data->>'basis' and r.spec->>'billType'=case when s.row_data->>'basis'='single' then 'final' else 'part' end and int8range((r.spec->>'estimateFromPaise')::bigint,(r.spec->>'estimateBelowPaise')::bigint) @> w.estimate::bigint`, w, q.now)
	if len(matches) == 1 {
		return matches[0]
	}
	return nil
}
