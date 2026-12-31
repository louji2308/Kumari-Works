package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"log"
	"time"
)

func (q *req) job(kind string, ids []string) M {
	state := "succeeded"
	if kind == "sync" {
		state = "queued"
	}
	id := q.str("insert into jobs(kind,owner_id,state,details,created_at) values($1,$2,$3,$4,$5) returning id::text", kind, q.user, state, M{"resourceIds": ids}, q.now)
	return q.one(jobSQL+"where id=$1", id)
}
func (q *req) alert(task, to string, tier int, due time.Time, reason, policy string) {
	q.exec("insert into alerts(task_id,policy_key,tier,recipient,state,details) values($1,$2,$3,$4,'delivered',$5) on conflict do nothing", task, policy, tier, to, M{"dueAt": due, "reason": reason})
}
func (q *req) alertCommand() any {
	m := q.one(alertSQL+"where id=$1", q.id)
	q.lock(m)
	require(m["recipientAssignmentId"] == q.assignment, "Only the recipient may update this alert")
	state := "acknowledged"
	if action(q.path) == "resolve" {
		state = "resolved"
	}
	require(m["status"] != "resolved", "Already resolved")
	q.exec("update alerts set state=$2,details=details||$3::jsonb,version=version+1 where id=$1", q.id, state, q.body)
	return q.one(alertSQL+"where id=$1", q.id)
}
func (q *req) tick() {
	q.exec("delete from authentication_rate where window_start<clock_timestamp()-interval '1 day'")
	q.exec(`update enrollment_invitations set used_at=clock_timestamp(),secret_sealed=null
		where used_at is null and expires_at<=clock_timestamp()`)

	for _, x := range q.all("select jsonb_build_object('id',s.work_id) from source_snapshots s join decisions d on s.work_id=d.work_id and d.current where s.updated_at<$1::timestamptz-make_interval(hours => $2) and d.result->>'state'<>'uncertain'", q.now, q.freshness) {
		q.evaluate(get(x, "id"))
	}
	for _, t := range q.all(taskSQL+"where exited_at is null and due_at is not null and owner is not null", q.now) {
		due, _ := time.Parse(time.RFC3339, get(t, "dueAt"))
		start, _ := time.Parse(time.RFC3339, get(t, "enteredAt"))
		for i, at := range []time.Time{start.Add(3 * due.Sub(start) / 4), due, due.AddDate(0, 0, 1), due.AddDate(0, 0, 3), due.AddDate(0, 0, 7)} {
			if q.now.Before(at) {
				continue
			}
			to := get(t, "ownerAssignmentId")
			if i >= 2 {
				to = q.owner([]string{"", "", "aee", "bdo", "pd"}[i])
			}
			q.alert(get(t, "id"), to, i+1, at, []string{"75% elapsed", "Due", "Supervisor review", "Block review", "District review"}[i], "local-v1")
		}
	}
}
func (a *App) atomic(ctx context.Context, fn func(*req)) (err error) {
	tx, err := a.DB.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("transaction failed: %v", v)
		}
	}()
	q := &req{App: a, ctx: ctx, tx: tx, user: "worker", request: uid()}
	q.exec("select pg_advisory_xact_lock(353502)")
	fn(q)
	return tx.Commit(ctx)
}
func (a *App) Step(ctx context.Context, scheduled bool) error {
	var pending bool
	if err := a.DB.QueryRow(ctx, "select exists(select from jobs where kind='sync' and state='queued')").Scan(&pending); err != nil {
		return err
	}
	var raw []byte
	var fetchErr error
	if pending || scheduled {
		if a.Source == "" && a.SourceFile == "" {
			// No feed was ever configured. Nothing was attempted, so the register is not degraded.
			if pending {
				if e := a.atomic(ctx, func(q *req) {
					q.exec("update jobs set state='failed',details=details||'{\"errorCode\":\"NO_SOURCE\"}'::jsonb where state='queued' and kind='sync'")
				}); e != nil {
					log.Print("worker could not close the sync request")
				}
			}
			return errNoSource
		}
		raw, fetchErr = a.load(ctx)
	}
	if fetchErr != nil {
		// Feed outage: degrade the register and keep the last-known-good snapshots. The cursor and the
		// freshness watermark do not move, and a feed failure never marks the register as conflicted.
		log.Printf("source unavailable: %s", feedErrorCode)
		if e := a.atomic(ctx, func(q *req) {
			q.clock()
			q.degrade(feedErrorCode)
			q.tick()
		}); e != nil {
			log.Print("worker degrade failed")
		}
		return fetchErr
	}
	err := a.atomic(ctx, func(q *req) {
		q.clock()
		if pending || scheduled {
			q.apply(raw, "", nil)
			q.exec("update jobs set state='succeeded' where state='queued' and kind='sync'")
		}
		q.tick()
	})
	if err != nil {
		// Data rejected (contract, revision or parse failure): the register is in conflict until a valid snapshot arrives.
		if e := a.atomic(ctx, func(q *req) {
			q.clock()
			q.exec("update sources set status='conflict' where code='register'")
			for _, m := range q.all("select jsonb_build_object('id',id) from works") {
				w := get(m, "id")
				q.evaluate(w)
			}

			q.exec("update jobs set state='failed',details=details||'{\"errorCode\":\"SOURCE_REJECTED\"}'::jsonb where state='queued'")
			q.tick()
		}); e != nil {
			log.Print("worker recovery failed")
		}
	}
	return err
}

// feedErrorCode is the only feed failure detail stored or logged. URLs and response bodies stay out of the database.
const feedErrorCode = "FEED_UNAVAILABLE"

var errNoSource = errors.New("no automated source is configured")

// degrade marks the register as degraded and re-evaluates every work. Eligibility is then provisional
// while the snapshot is within the freshness limit, and suppressed after it.
func (q *req) degrade(code string) {
	q.exec(`update sources set status=case when status='conflict' then status else 'degraded' end,
		last_error_code=$1,last_error_at=$2,degraded_since=coalesce(degraded_since,$2) where code='register'`, code, q.now)
	q.exec("update jobs set state='failed',details=details||jsonb_build_object('errorCode',$1::text) where state='queued' and kind='sync'", code)
	for _, m := range q.all("select jsonb_build_object('id',id) from works") {
		q.evaluate(get(m, "id"))
	}
}
func (a *App) Init(ctx context.Context) (map[string]string, error) {
	tokens := map[string]string{}
	err := a.atomic(ctx, func(q *req) {
		q.exec("insert into runtime(mode) values($1) on conflict do nothing", a.Mode)
		q.clock()
		q.exec("insert into sources(code,kind,config_ref,status) values('register','snapshot','env','missing') on conflict do nothing")
		if a.Mode != "test" || q.str("select count(*)::text from officers") != "0" {
			return
		}
		for k, grants := range seedGrants {
			role := k
			if k == "alternate" {
				role = "prep"
			}
			user := q.str("insert into officers(subject,display_name,synthetic) values($1,$2,true) returning id::text", k, "Local "+k)
			as := q.str("insert into assignments(officer_id,role_code,valid_during,order_ref,scope,acting) values($1,$2,tstzrange(now(),null),'LOCAL-ONLY','{\"district\":true}',$3) returning id::text", user, role, k == "alternate")
			raw := make([]byte, 32)
			_, e := rand.Read(raw)
			check(e)
			token := hex.EncodeToString(raw)
			tokens[k] = token
			q.exec("insert into identities(token_hash,assignment_id,permissions,expires_at,seeded) values($1,$2,$3,now()+interval '7 days',true)", hash([]byte(token)), as, append(grants, "read", "self", "download", "evaluate"))
		}
		// A test identity limited to one scheme (PIPE). It exercises work-level scope in tests/scope.py.
		scoped := q.str("insert into officers(subject,display_name,synthetic) values('ae-pipe','Local ae-pipe',true) returning id::text")
		as := q.str(`insert into assignments(officer_id,role_code,valid_during,order_ref,scope,acting) values($1,'ae',tstzrange(now(),null),'LOCAL-ONLY','{"schemes":["PIPE"]}',false) returning id::text`, scoped)
		raw := make([]byte, 32)
		_, e := rand.Read(raw)
		check(e)
		token := hex.EncodeToString(raw)
		tokens["ae-pipe"] = token
		q.exec("insert into identities(token_hash,assignment_id,permissions,expires_at,seeded) values($1,$2,$3,now()+interval '7 days',true)", hash([]byte(token)), as, []string{"measure", "evidence", "upload", "act", "receive", "read", "self", "download", "evaluate"})
	})
	return tokens, err
}

// seedGrants defines the development principals and the baseline grants of each role.
var seedGrants = map[string][]string{
	"pd":     {"source_read", "receive", "act", "assign", "refer", "audit", "plan", "finance", "export", "notify", "publish", "admin_read", "policy_review", "delegate"},
	"data":   {"source_read", "receive", "ingest", "upload", "admin_read", "test", "policy", "evaluate"},
	"prep":   {"prepare", "act", "receive", "upload", "evidence"},
	"ae":     {"measure", "evidence", "upload", "act", "receive"},
	"aee":    {"inspect", "check", "plan", "act", "receive"},
	"qc":     {"qc", "notify", "act", "receive"},
	"review": {"scrutinise", "act", "receive"},
	"bdo":    {"approve", "act", "receive", "refer"},
	"acc":    {"reconcile", "finance", "act", "receive", "export"},
	"os":     {"measure", "upload", "evidence", "receive", "act"},
	"vp":     {"refer", "read"}, "col": {"audit", "refer", "read", "plan"}, "alternate": {"prepare", "act", "receive", "upload", "evidence"},
}

func (a *App) Rotate(ctx context.Context, role string) (string, error) {
	if a.Mode != "test" {
		return "", errors.New("token rotation is available only in test mode")
	}
	raw := make([]byte, 32)
	if _, e := rand.Read(raw); e != nil {
		return "", e
	}
	token := hex.EncodeToString(raw)
	err := a.atomic(ctx, func(q *req) {
		q.clock()
		grants, ok := grantsFor(role)
		require(ok, "Unknown identity")
		assignment := q.str(`select a.id::text from assignments a join officers o on a.officer_id=o.id
   where o.subject=$1 and a.order_ref='LOCAL-ONLY' and o.active and a.revoked_at is null and a.valid_during @> now()`, role)
		q.exec("delete from identities where assignment_id=$1 and seeded is distinct from false", assignment)
		q.exec("insert into identities(token_hash,assignment_id,permissions,expires_at,seeded) values($1,$2,$3,now()+interval '7 days',true)", hash([]byte(token)), assignment, append(grants, "read", "self", "download", "evaluate"))
	})
	return token, err
}
