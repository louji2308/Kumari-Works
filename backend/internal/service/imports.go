package service

import (
	"strings"
	"time"
)

const importSQL = `select jsonb_strip_nulls(jsonb_build_object(
 'id',id,'version',version,'source','register','state',state,'artifactId',artifact_id,
 'validRows',coalesce(summary->'rows','0'::jsonb),'invalidRows',jsonb_array_length(issues),
 'checksum',checksum,'createdAt',created_at,'fileName',summary->>'fileName',
 'previewRows',summary->'previewRows','mappingId',mapping_id)) from batches`

// Capture user input problems only. Operational/database errors abort the transaction.
func inspect(issues *[]M, row int, fn func()) {
	defer func() {
		if value := recover(); value != nil {
			problem, ok := value.(issue)
			if !ok || (problem.status != 422 && problem.status != 409) {
				panic(value)
			}
			column := "record"
			if problem.code == "INCOMPLETE" {
				column = strings.TrimPrefix(problem.detail, "Missing ")
			}
			*issues = append(*issues, M{"code": problem.code, "message": problem.detail, "row": row, "column": column})
		}
	}()
	fn()
}

func (q *req) checkRevision(x M, previous M) time.Time {
	at := q.now
	if x["asOf"] == "TEST_NOW" {
		input(q.Mode == "test", "TEST_NOW is for isolated tests only")
	} else {
		at, _ = time.Parse(time.RFC3339, get(x, "asOf"))
		input(!at.After(q.now.Add(5*time.Minute)), "Future watermark")
	}
	if previous != nil && hash(bytesOf(previous)) != hash(bytesOf(x)) {
		require(num(previous["revision"]) < num(x["revision"]), "A source changed without a newer revision")
		for _, key := range []string{"agreement", "ratePaise", "unit", "basis", "block", "scheme", "triggerBps", "capQty"} {
			require(get(previous, key) == get(x, key), "Contract or scope change requires independent review")
		}
	}
	return at
}

func (q *req) priorRecord(code string) M {
	rows := q.all("select r.payload from works w join source_records r on w.source_record=r.id where w.code=$1", code)
	if len(rows) == 0 {
		return nil
	}
	return rows[0]
}

func (q *req) stageImport() any {
	b := q.body
	input(b["sourceId"] == q.sourceID() && b["mappingVersion"] == "kw.csv.v1", "Use the register source and kw.csv.v1 mapping")
	var raw []byte
	var meta M
	check(q.scan(`select content,metadata from artifacts where id=$1 and state='clean' and uploader=$2
  and metadata->>'kind'='import' and kw.is_district()`, b["artifactId"], q.user).Scan(&raw, &meta))
	format := get(b, "format")
	input(format == importMIME[get(meta, "mime")], "Declared format and upload type differ")
	// An optional administrator-reviewed profile adapts provider columns and units. The canonical rules still apply.
	var profile *importProfile
	if id := get(b, "mappingId"); id != "" {
		profile = q.publishedProfile(id)
	}
	// The same bytes under a different profile would publish a different register. Refuse that instead of reusing the batch.
	for _, existing := range q.all("select jsonb_build_object('mapping',coalesce(mapping_id::text,'')) from batches where source_id=$1 and checksum=$2", q.sourceID(), hash(raw)) {
		require(get(existing, "mapping") == q.profileID(profile), "This file is already staged with a different input profile")
	}
	var table []fields
	issues := []M{}
	inspect(&issues, 0, func() { table = readRows(raw, format) })
	preview := []M{}
	seen := map[string]bool{}
	for i, row := range table {
		inspect(&issues, i+1, func() {
			x := canonical(profile.mapping().apply(row))
			code := get(x, "code")
			input(!seen[code], "Duplicate work code")
			seen[code] = true
			q.checkRevision(x, q.priorRecord(code))
			if len(preview) < 10 {
				preview = append(preview, x)
			}
		})
	}
	state := "preview"
	for _, problem := range issues {
		state = "incomplete"
		if problem["code"] != "INCOMPLETE" {
			state = "rejected"
			break
		}
	}
	summary := M{"fileName": meta["fileName"], "rows": max(0, len(table)-len(issues)), "creator": q.user, "previewRows": preview}
	// If the worker loaded this exact file already, attach the review artifact
	// without reopening a committed batch or replacing the first uploader.
	id := q.str(`insert into batches(source_id,artifact_id,checksum,state,summary,issues,mapping_id)
  values($1,$2,$3,$4,$5,$6,nullif($7,'')::uuid) on conflict(source_id,checksum) do update set
  artifact_id=coalesce(batches.artifact_id,excluded.artifact_id),
  summary=case when batches.artifact_id is null then excluded.summary else batches.summary end
  returning id::text`, b["sourceId"], b["artifactId"], hash(raw), state, summary, issues, q.profileID(profile))
	return q.job("preview", []string{id})
}
