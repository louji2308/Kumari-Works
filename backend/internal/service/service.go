package service

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	js "github.com/santhosh-tekuri/jsonschema/v6"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type M = map[string]any
type App struct {
	DB         *pgxpool.Pool
	Mode       string
	Source     string
	SourceFile string
	// SourceDir is the watched folder for file_drop connectors. SourceDatabase is the URI for postgres_view
	// connectors. Both come from service configuration only.
	SourceDir      string
	SourceDatabase string
	Cors           string
	Secret         []byte // KW_SECRET_KEY: seals TOTP secrets. Sign-in is refused when absent.
	hashSlots      chan struct{}
}
type req struct {
	*App
	ctx                                                   context.Context
	tx                                                    pgx.Tx
	r                                                     *http.Request
	now                                                   time.Time
	freshness                                             int // hours; from runtime.freshness_hours
	user, assignment, role, key, request, path, id, token string
	perms                                                 []string
	body                                                  M
	version                                               int
	data                                                  []byte
}
type route struct {
	Method, Path, Name, Mode, Perm string
	Status                         int
	Lock, Input, Sensitive         bool
}
type issue struct {
	status       int
	code, detail string
}

func fail(status int, code, detail string) { panic(issue{status, code, detail}) }
func require(ok bool, msg string) {
	if !ok {
		fail(409, "CONFLICT", msg)
	}
}
func input(ok bool, msg string) {
	if !ok {
		fail(422, "INVALID", msg)
	}
}
func check(err error) {
	if err != nil {
		panic(err)
	}
}
func get(m M, k string) string {
	if m[k] == nil {
		return ""
	}
	return fmt.Sprint(m[k])
}
func num(x any) int {
	switch v := x.(type) {
	case int:
		return v
	case float64:
		return int(v)
	case int64:
		return int(v)
	case nil:
		return 0
	}
	n, e := strconv.Atoi(fmt.Sprint(x))
	input(e == nil, "Expected an integer")
	return n
}
func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func bytesOf(v any) []byte { b, e := json.Marshal(v); check(e); return b }
func normalized(v any) any { var x any; check(json.Unmarshal(bytesOf(v), &x)); return x }
func list(v any) []any {
	if v == nil {
		return []any{}
	}
	return normalized(v).([]any)
}
func has(a []string, k string) bool {
	for _, s := range a {
		if s == k {
			return true
		}
	}
	return false
}
func uid() string                    { return uuid.NewString() }
func (q *req) allowed(p string) bool { return has(q.perms, p) }
func (q *req) must(p string) {
	if !q.allowed(p) {
		fail(403, "DENIED", "Permission required: "+p)
	}
}
func (q *req) exec(sql string, v ...any) int64 {
	tag, e := q.tx.Exec(q.ctx, sql, v...)
	check(e)
	return tag.RowsAffected()
}
func (q *req) scan(sql string, v ...any) pgx.Row { return q.tx.QueryRow(q.ctx, sql, v...) }
func (q *req) str(sql string, v ...any) string {
	var s string
	check(q.scan(sql, v...).Scan(&s))
	return s
}
func (q *req) all(sql string, v ...any) []M {
	rows, err := q.tx.Query(q.ctx, sql, v...)
	check(err)
	defer rows.Close()
	a := []M{}
	for rows.Next() {
		var m M
		check(rows.Scan(&m))
		a = append(a, m)
	}
	check(rows.Err())
	return a
}
func (q *req) one(sql string, v ...any) M {
	a := q.all(sql, v...)
	if len(a) == 0 {
		fail(404, "NOT_FOUND", "Record not found")
	}
	return a[0]
}
func (q *req) lock(m M) {
	if q.version != num(m["version"]) {
		fail(412, "STALE", "Refresh and review the current version")
	}
}
func (q *req) audit(work, claim, entity, action string, detail M) {
	if detail == nil {
		detail = M{}
	}
	q.exec("insert into audit(request_id,entity_id,actor_ref,action,body,work_id,claim_id,at_time) values($1,$2,$3,$4,$5,nullif($6,'')::uuid,nullif($7,'')::uuid,$8)", q.request, entity, q.user, action, detail, work, claim, q.now)
	if work != "" {
		q.exec("insert into changes(work_id,kind,entity_id) values($1,$2,$3)", work, action, entity)
	}
}
func (q *req) clock() {
	check(q.scan("select now()+offset_days*interval '1 day',freshness_hours from runtime where mode=$1", q.Mode).Scan(&q.now, &q.freshness))
}
func (q *req) touchSession() {
	header := q.r.Header.Get("Authorization")
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || len(token) < 32 || len(token) > 200 {
		fail(401, "LOGIN", "Bearer token required")
	}
	q.token = hash([]byte(token))
	// Touch outside the read-only snapshot. Never extend a session that has
	// expired or been removed by a concurrent credential change.
	_, err := q.DB.Exec(q.ctx, `update identities set last_seen_at=clock_timestamp()
		where token_hash=$1 and not seeded and expires_at>clock_timestamp()
		and last_seen_at>clock_timestamp()-make_interval(mins=>$2)`, q.token, idleMinutes)
	check(err)
}

func (q *req) authenticate() {
	e := q.scan(`select o.id::text,a.id::text,a.role_code,i.permissions
		from identities i join assignments a on i.assignment_id=a.id
		join officers o on o.id=a.officer_id
		left join officer_accounts c on c.officer_id=o.id
		where i.token_hash=$1 and i.expires_at>clock_timestamp() and o.active
		and a.revoked_at is null and a.valid_during @> clock_timestamp()
		and (i.seeded or i.last_seen_at>clock_timestamp()-make_interval(mins=>$3))
		and (o.synthetic and $2='test' or
		    not o.synthetic and not i.seeded and c.state='active' and a.order_ref='IDENTITY')`,
		q.token, q.Mode, idleMinutes).Scan(&q.user, &q.assignment, &q.role, &q.perms)
	if errors.Is(e, pgx.ErrNoRows) {
		fail(401, "LOGIN", "Access expired or revoked")
	}
	check(e)
	// Work visibility functions in db/003_scope.sql read this value for the rest of the transaction.
	q.str("select set_config('kw.assignment', $1, true)", q.assignment)
}

//go:embed routes.json
var spec []byte

func (a *App) Handler() http.Handler {
	var cfg struct {
		Routes  []route
		Schemas M
	}
	check(json.Unmarshal(spec, &cfg))
	c := js.NewCompiler()
	c.AssertFormat()
	check(c.AddResource("urn:kw", cfg.Schemas))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if a.DB.Ping(r.Context()) != nil {
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, "ok")
	})
	for _, rt := range cfg.Routes {
		if a.Mode != "test" && rt.Mode != "all" {
			continue
		}
		var in *js.Schema
		if rt.Input {
			in = c.MustCompile("urn:kw#/operations/" + rt.Name)
		}
		out := c.MustCompile("urn:kw#/operations/result" + rt.Name)
		mux.HandleFunc(rt.Method+" /api/v1"+rt.Path, func(w http.ResponseWriter, r *http.Request) { a.handle(w, r, rt, in, out) })
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		origin := r.Header.Get("Origin")
		if a.Mode == "pilot" && origin != "" && origin != a.Cors {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if origin != "" && origin == a.Cors {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type,Idempotency-Key,If-Match")
			w.Header().Set("Access-Control-Expose-Headers", "ETag,X-Request-ID")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT")
			if r.Method == "OPTIONS" {
				w.WriteHeader(204)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
func (a *App) handle(w http.ResponseWriter, r *http.Request, rt route, in, out *js.Schema) {
	q := &req{ctx: r.Context(), App: a, r: r, request: uid(), path: rt.Path}
	w.Header().Set("X-Request-ID", q.request)
	defer func() {
		if rec := recover(); rec != nil {
			e := issue{500, "INTERNAL", "Request failed. Quote the request ID."}
			switch z := rec.(type) {
			case issue:
				e = z
			case *pgconn.PgError:
				if strings.HasPrefix(z.Code, "23") || z.Code == "40001" || z.Code == "40P01" {
					e = issue{409, "CONSTRAINT", "Concurrent or inconsistent update"}
				} else {
					log.Printf("request=%s database error %s", q.request, z.Code)
				}
			case error:
				if errors.Is(z, pgx.ErrNoRows) {
					e = issue{404, "NOT_FOUND", "Record not found"}
				} else {
					log.Printf("request=%s error=%T", q.request, z)
				}
			default:
				log.Printf("request=%s unexpected failure", q.request)
			}
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(e.status)
			w.Write(bytesOf(M{"type": "urn:kw:" + e.code, "title": http.StatusText(e.status), "detail": e.detail, "status": e.status, "code": e.code, "requestId": q.request}))
		}
	}()
	for _, part := range strings.Split(rt.Path, "/") {
		if strings.HasPrefix(part, "{") {
			q.id = r.PathValue(strings.Trim(part, "{}"))
			_, err := uuid.Parse(q.id)
			input(err == nil, "UUID expected")
		}
	}
	// Public operations (sign-in) take no bearer and store no response: a session token must never reach the idempotency table.
	public := rt.Perm == "public"
	identity := strings.HasPrefix(rt.Path, "/identity/")
	write := rt.Method != "GET"
	storeResponse := write && !rt.Sensitive
	if public && !a.authBudget(q.ctx, r.RemoteAddr, rt.Path) {
		w.Header().Set("Retry-After", "300")
		fail(429, "AUTH_RATE_LIMIT", "Too many requests. Wait a few minutes and try again.")
	}
	if write {
		var e error
		if !public {
			q.key = r.Header.Get("Idempotency-Key")
			_, e = uuid.Parse(q.key)
			input(e == nil, "Idempotency-Key must be a UUID")
		}
		if rt.Lock {
			s := r.Header.Get("If-Match")
			if len(s) < 3 || s[0] != '"' || s[len(s)-1] != '"' {
				fail(428, "VERSION_REQUIRED", "Send quoted If-Match")
			}
			q.version = num(s[1 : len(s)-1])
		}
		limit := int64(9 << 20)
		if public {
			limit = 8 << 10
		} else if identity {
			limit = 24 << 10
		}
		q.data, e = io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		if e != nil {
			fail(413, "SIZE", "Upload too large")
		}
		if rt.Method != "PUT" {
			if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
				fail(415, "JSON", "Use application/json")
			}
			input(json.Unmarshal(q.data, &q.body) == nil, "Invalid JSON")
			if e = in.Validate(q.body); e != nil {
				fail(422, "SCHEMA", "Check body against "+rt.Name+" in the API contract")
			}
		} else if r.Header.Get("Content-Type") != "application/octet-stream" {
			fail(415, "BINARY", "Use application/octet-stream")
		}
	}
	if !public {
		q.touchSession()
	} else if a.hashSlots != nil && rt.Path != "/auth/enrollment/start" {
		select {
		case a.hashSlots <- struct{}{}:
			defer func() { <-a.hashSlots }()
		default:
			w.Header().Set("Retry-After", "2")
			fail(429, "AUTH_BUSY", "Sign-in is busy. Try again shortly.")
		}
	}
	var e error
	opts := pgx.TxOptions{}
	if !write {
		opts.IsoLevel = pgx.RepeatableRead
		opts.AccessMode = pgx.ReadOnly
	}
	q.tx, e = a.DB.BeginTx(q.ctx, opts)
	check(e)
	defer q.tx.Rollback(context.Background())
	if public {
		var result any
		if rt.Path == "/auth/login" {
			result = q.login()
		} else {
			result = q.enrollment()
		}
		result = normalized(result)
		if e = out.Validate(result); e != nil {
			panic(fmt.Errorf("response contract %s: %w", rt.Name, e))
		}
		check(q.tx.Commit(q.ctx))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(rt.Status)
		w.Write(bytesOf(result))
		return
	}
	q.authenticate()
	q.must(rt.Perm)
	if write {
		q.exec("select pg_advisory_xact_lock(353502)")
		q.authenticate()
		q.must(rt.Perm)
	}
	q.clock()
	q.scopePath(r, rt.Path)
	var result any
	op := r.Method + " " + r.URL.Path
	digest := hash(append([]byte(r.Header.Get("If-Match")+"|"), q.data...))
	if storeResponse {
		var h string
		err := q.scan("select request_hash,response from idempotency where principal=$1 and operation=$2 and key=$3", q.user, op, q.key).Scan(&h, &result)
		if err == nil {
			require(h == digest, "Idempotency key reused for another payload")
		} else if !errors.Is(err, pgx.ErrNoRows) {
			check(err)
		}
	}
	if result == nil {
		switch {
		case identity && write:
			result = q.writeIdentity()
		case identity:
			result = q.readIdentity()
		case write:
			result = q.command()
		default:
			result = q.read()
		}
		if b, ok := result.([]byte); ok {
			check(q.tx.Commit(q.ctx))
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", "attachment")
			w.Write(b)
			return
		}
		result = normalized(result)
		if e = out.Validate(result); e != nil {
			panic(fmt.Errorf("response contract %s: %w", rt.Name, e))
		}
		if storeResponse {
			q.exec("insert into idempotency values($1,$2,$3,$4,$5,now()+interval '30 days')", q.user, op, q.key, digest, result)
		}
		if write && !identity {
			q.audit("", "", q.user, rt.Name, M{"reason": rt.Path})
		}
	}
	check(q.tx.Commit(q.ctx))
	if m, ok := result.(M); ok && m["version"] != nil {
		w.Header().Set("ETag", fmt.Sprintf("\"%d\"", num(m["version"])))
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(rt.Status)
	w.Write(bytesOf(result))
}
func Open(ctx context.Context) (*App, error) {
	mode := os.Getenv("KW_MODE")
	if mode != "test" && mode != "pilot" {
		return nil, errors.New("set KW_MODE=test or pilot")
	}
	origin := os.Getenv("KW_ORIGIN")
	if mode == "pilot" {
		u, err := url.Parse(origin)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
			u.Opaque != "" || origin != "https://"+u.Host {
			return nil, errors.New("pilot requires KW_ORIGIN set to the exact public HTTPS origin")
		}
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL required")
	}
	cfg, e := pgxpool.ParseConfig(databaseURL)
	if e != nil {
		return nil, e
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = "kw,pg_catalog"
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "15000"
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		return nil, e
	}
	secret, e := parseSecretKey(os.Getenv("KW_SECRET_KEY"))
	if e != nil {
		db.Close()
		return nil, e
	}
	if mode == "pilot" && len(secret) != 32 {
		db.Close()
		return nil, errors.New("pilot requires KW_SECRET_KEY")
	}
	return &App{DB: db, Mode: mode, Source: os.Getenv("KW_SOURCE_URL"), SourceFile: os.Getenv("KW_SOURCE_FILE"), SourceDir: os.Getenv("KW_SOURCE_DIR"), SourceDatabase: os.Getenv("KW_SOURCE_DATABASE_URL"), Cors: origin, Secret: secret, hashSlots: make(chan struct{}, 4)}, nil
}
