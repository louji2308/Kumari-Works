package service

import (
	"context"
	"errors"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Connectors are administrator-owned schedules for the register feed. Each one fetches from a single
// approved place and applies the result through the same path as a reviewed upload: the published input
// profile is used when one is named, the register degrades on outage, and rejected data puts it in conflict.
// Connectors never retire works that a later snapshot leaves out.

const connectorSQL = `select jsonb_strip_nulls(jsonb_build_object('id',id,'version',version,'name',name,'kind',kind,'endpoint',endpoint,'mappingKey',mapping_key,'intervalMinutes',interval_minutes,'enabled',enabled,'nextRunAt',next_run_at,'lastAttemptAt',last_attempt_at,'lastSuccessAt',last_success_at,'lastErrorCode',last_error_code,'createdAt',created_at)) from source_connectors `

var (
	connectorKinds = map[string]bool{"https_feed": true, "postgres_view": true, "file_drop": true}
	connectorName  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)
	connectorFile  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,199}\.(csv|json|xml|xlsx)$`)
)

// connectorRun is the due connector snapshot used by one worker pass.
type connectorRun struct {
	id, name, kind, endpoint, mapping string
	interval                          int
}

// endpointProblem explains why an endpoint is unusable. The text is fixed and never echoes the endpoint.
func (a *App) endpointProblem(kind, endpoint string) string {
	switch kind {
	case "https_feed":
		u, err := url.Parse(endpoint)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return "An HTTPS feed needs an address without credentials or a query string"
		}
		local := a.Mode == "test" && u.Scheme == "http" && strings.HasPrefix(endpoint, "http://127.0.0.1:")
		if u.Scheme != "https" && !local {
			return "An HTTPS feed needs an https address"
		}
	case "file_drop":
		if !connectorFile.MatchString(endpoint) {
			return "A file drop needs a file name such as works.csv"
		}
	case "postgres_view":
		if endpoint != "" {
			return "A database view takes no address. It reads the configured database"
		}
	}
	return ""
}

// publishedMapping reports whether a profile key currently has a published version.
func (q *req) publishedMapping(key string) bool {
	return q.str("select exists(select from import_mappings where mapping_key=$1 and state='published')::text", key) == "true"
}

func (q *req) connectorCommand() any {
	switch q.path {
	case "/connectors":
		name := get(q.body, "name")
		input(connectorName.MatchString(name), "Use 2 to 63 lowercase letters, digits or hyphens for the connector name")
		require(q.str("select exists(select from source_connectors where name=$1)::text", name) == "false", "A connector with this name already exists")
		kind := get(q.body, "kind")
		input(connectorKinds[kind], "Choose https_feed, postgres_view or file_drop")
		endpoint := get(q.body, "endpoint")
		if msg := q.endpointProblem(kind, endpoint); msg != "" {
			input(false, msg)
		}
		interval := num(q.body["intervalMinutes"])
		input(interval >= 5 && interval <= 10080, "Use an interval from 5 minutes to 7 days")
		mapping := get(q.body, "mappingKey")
		if mapping != "" {
			require(q.publishedMapping(mapping), "Publish the input profile before connecting it")
		}
		if kind == "postgres_view" {
			require(q.SourceDatabase != "", "The database view is not configured on this server")
		}
		if kind == "file_drop" {
			require(q.SourceDir != "", "The file drop folder is not configured on this server")
		}
		enabled := true
		if v, ok := q.body["enabled"].(bool); ok {
			enabled = v
		}
		id := q.str(`insert into source_connectors(name,kind,endpoint,mapping_key,interval_minutes,enabled,created_by)
			values($1,$2,nullif($3,''),nullif($4,''),$5,$6,$7) returning id::text`, name, kind, endpoint, mapping, interval, enabled, q.user)
		q.audit("", "", id, "ConnectorCreated", M{"kind": kind})
		return q.one(connectorSQL+"where id=$1", id)
	case "/connectors/{connectorId}/update":
		m := q.one(connectorSQL+"where id=$1", q.id)
		q.lock(m)
		kind := get(m, "kind")
		endpoint := get(m, "endpoint")
		if _, ok := q.body["endpoint"]; ok {
			endpoint = get(q.body, "endpoint")
		}
		if msg := q.endpointProblem(kind, endpoint); msg != "" {
			input(false, msg)
		}
		interval := num(m["intervalMinutes"])
		if v, ok := q.body["intervalMinutes"]; ok {
			interval = num(v)
		}
		input(interval >= 5 && interval <= 10080, "Use an interval from 5 minutes to 7 days")
		mapping := get(m, "mappingKey")
		if _, ok := q.body["mappingKey"]; ok {
			mapping = get(q.body, "mappingKey")
		}
		if mapping != "" {
			require(q.publishedMapping(mapping), "Publish the input profile before connecting it")
		}
		enabled := m["enabled"] == true
		if v, ok := q.body["enabled"].(bool); ok {
			enabled = v
		}
		q.exec(`update source_connectors set endpoint=nullif($2,''),mapping_key=nullif($3,''),interval_minutes=$4,enabled=$5,
			version=version+1,next_run_at=case when $5 and not enabled then $6 else next_run_at end where id=$1`,
			q.id, endpoint, mapping, interval, enabled, q.now)
		q.audit("", "", q.id, "ConnectorUpdated", M{"enabled": enabled})
		return q.one(connectorSQL+"where id=$1", q.id)
	case "/connectors/{connectorId}/run":
		m := q.one(connectorSQL+"where id=$1", q.id)
		require(m["enabled"] == true, "Enable the connector before running it")
		// The worker picks the connector up on its next pass. The request never fetches the source itself.
		q.exec("update source_connectors set next_run_at=$2 where id=$1", q.id, q.now)
		return q.one(connectorSQL+"where id=$1", q.id)
	}
	panic("unknown connector operation")
}

// RunConnectors fetches and applies every enabled connector that is due. Each connector is independent:
// one failure is recorded on that connector and does not stop the others.
func (a *App) RunConnectors(ctx context.Context) error {
	var now time.Time
	if err := a.DB.QueryRow(ctx, "select now()+offset_days*interval '1 day' from runtime where mode=$1", a.Mode).Scan(&now); err != nil {
		return err
	}
	rows, err := a.DB.Query(ctx, `select id::text,name,kind,coalesce(endpoint,''),coalesce(mapping_key,''),interval_minutes
		from source_connectors where enabled and next_run_at<=$1 order by next_run_at,name limit 20`, now)
	if err != nil {
		return err
	}
	var due []connectorRun
	for rows.Next() {
		var c connectorRun
		if err := rows.Scan(&c.id, &c.name, &c.kind, &c.endpoint, &c.mapping, &c.interval); err != nil {
			rows.Close()
			return err
		}
		due = append(due, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var first error
	for _, c := range due {
		if e := a.runConnector(ctx, c); e != nil && first == nil {
			first = e
		}
	}
	return first
}

func (a *App) runConnector(ctx context.Context, c connectorRun) error {
	raw, code := a.fetchConnector(ctx, c)
	if code != "" {
		// A feed outage degrades the register like the single configured feed does. Missing files and
		// unconfigured connectors only record their own status.
		if e := a.atomic(ctx, func(q *req) {
			q.clock()
			q.recordConnector(c.id, code)
			if code == feedErrorCode {
				q.degrade(code)
			}
		}); e != nil {
			log.Printf("connector status could not be recorded: %v", e)
		}
		log.Printf("connector skipped: %s", code)
		if code == feedErrorCode {
			return errors.New("connector feed unavailable")
		}
		return nil
	}
	err := a.atomic(ctx, func(q *req) {
		q.clock()
		var profile *importProfile
		if c.mapping != "" {
			id := q.str("select coalesce((select id::text from import_mappings where mapping_key=$1 and state='published'),'')", c.mapping)
			if id == "" {
				q.recordConnector(c.id, "NO_PROFILE")
				return
			}
			profile = q.publishedProfile(id)
		}
		q.apply(raw, "", profile)
		q.exec(`update source_connectors set last_attempt_at=$2,last_success_at=$2,last_error_code=null,
			next_run_at=$2::timestamptz+make_interval(mins=>interval_minutes) where id=$1`, c.id, q.now)
	})
	if err != nil {
		// Rejected data: the register is in conflict until a valid snapshot arrives, as for the single feed.
		log.Print("connector data rejected; the register is in conflict")
		if e := a.atomic(ctx, func(q *req) {
			q.clock()
			q.exec("update sources set status='conflict' where code='register'")
			for _, m := range q.all("select jsonb_build_object('id',id) from works") {
				q.evaluate(get(m, "id"))
			}
			q.recordConnector(c.id, "SOURCE_REJECTED")
			q.tick()
		}); e != nil {
			log.Print("connector recovery failed")
		}
	}
	return err
}

func (q *req) recordConnector(id, code string) {
	q.exec("update source_connectors set last_attempt_at=$2,last_error_code=$3,next_run_at=$2::timestamptz+make_interval(mins=>interval_minutes) where id=$1", id, q.now, code)
}

// fetchConnector returns the snapshot, or a fixed code that says why none was read.
func (a *App) fetchConnector(ctx context.Context, c connectorRun) ([]byte, string) {
	if a.endpointProblem(c.kind, c.endpoint) != "" {
		return nil, "INVALID_ENDPOINT"
	}
	switch c.kind {
	case "https_feed":
		raw, err := a.httpsSnapshot(ctx, c.endpoint)
		if err != nil {
			return nil, feedErrorCode
		}
		return raw, ""
	case "postgres_view":
		if a.SourceDatabase == "" {
			return nil, "NOT_CONFIGURED"
		}
		raw, err := a.databaseSnapshot(ctx, a.SourceDatabase)
		if err != nil {
			return nil, feedErrorCode
		}
		return raw, ""
	case "file_drop":
		return a.fileSnapshot(c.endpoint)
	}
	return nil, "INVALID_ENDPOINT"
}

// fileSnapshot reads one named file from the watched folder. A name cannot contain a separator, so the
// read stays inside the folder. Symbolic links and other non-regular files are not read.
func (a *App) fileSnapshot(name string) ([]byte, string) {
	if a.SourceDir == "" {
		return nil, "NOT_CONFIGURED"
	}
	path := filepath.Join(a.SourceDir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, "FILE_MISSING"
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, "FILE_MISSING"
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 8388609))
	if err != nil {
		return nil, feedErrorCode
	}
	if len(raw) > 8388608 {
		return nil, "FILE_TOO_LARGE"
	}
	return raw, ""
}
