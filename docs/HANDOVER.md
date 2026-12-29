# Handover · Kumari Works (KKH-35 road and works billing and monitoring)

Read this file from the top before changing anything. It explains what the project is, what has been built, what is verified, what is not, and what to do next. It was written at the end of the sign-in and verification work on branch `development`.

Companion documents, all in the repository:
- `AGENTS.md` (repo root): standing instructions for agents. Its rules override defaults.
- `README.md`, `docs/NEXT.md`: product and milestone context.
- `docs/INTEGRATION-PLAN.md`: the integration plan, decisions, progress log and defect list. Read it second.
- `backend/README.md`, `backend/docs/handbook.md`, `backend/docs/gates.md`, `backend/docs/import.md`, `backend/docs/verification.md`.

---

## 1. What the project is

- A district road and works billing and monitoring product for Kanniyakumari (KKH-35). It tracks works, measurements, evidence, eligibility for billing, claims, approvals, payments, and alerts.
- Two parts:
  - `frontend/index.html`: a single self-contained HTML file (about 1.5 MB, fonts embedded as base64). It has a demo mode with synthetic fixtures and a connected, read-only mode that talks to the backend.
  - `backend/`: a Go 1.25 module with a PostgreSQL 16 schema `kw`. It exposes an HTTP API under `/api/v1`.
- Target: a phone web app first, later packaged as an Android APK (Capacitor). The browser shows the phone-frame mockup only on desktop (`@media not all and (min-width:700px) and (hover:hover) and (pointer:fine)` turns the frame off elsewhere). Phones and the APK render full screen with `env(safe-area-inset-*)`.
- Both English and Tamil must be kept working. Tamil strings added in this work are provisional and need a native review.
- The product does not move money. Accounts are local simulations. No real TNRD (government portal) connection exists yet.

## 2. Standing rules (from the user and AGENTS.md)

- Synthetic data and test identities only. Never read, print or store an existing secret. Never read `.env` contents. Keep credentials, session tokens, departmental files and screenshots out of the repo, commits, logs and prompts.
- Do not point tests at a shared database. Use a fresh, disposable PostgreSQL. Do not remove volumes. Do not touch the user's own containers (`kumari-works-dev-*`, `golden-hour-osrm-1`, `gh-osrm`).
- Work on the current branch (`development`). Commit once per task. Do not merge into `main` until the user asks at the end. Push only when asked; the user asked for pushes on this branch in the latest instruction.
- Commit messages end with `Co-Authored-By: Claude Haiku 5.5 <noreply@anthropic.com>`.
- No dead code. Remove unused functions, imports and files before committing.
- Contract changes: edit `backend/scripts/contract.py` (and `backend/api/target.yaml` as the base), then run `python scripts/contract.py` in `backend/`. This regenerates `api/openapi.yaml`, `api/runtime.csv` and `internal/service/routes.json` together. CI expects no diff after regeneration.
- New database changes are new numbered migrations in `backend/db/`. Never edit an applied migration.
- Treat the server as authoritative in connected mode. Use UUIDs for identifiers and keep display codes separate. Keep money as integer paise. Show stale or incomplete data clearly. Do not show fixtures silently on API failure.
- Writes send `Idempotency-Key` and, where the operation locks, a quoted `If-Match`.
- The user prefers: approve recommended defaults, report exactly what was run and what was not, and avoid asking when a sensible default exists.

## 3. Repository map

```
Kumari-works/
  AGENTS.md, README.md, docs/NEXT.md, docs/HANDOVER.md (this file)
  docs/INTEGRATION-PLAN.md      plan, decisions, progress, defect list
  frontend/index.html           the app (single file)
  tools/
    check.py                    structure check, run from repo root
    dev.py                      local launcher: `python tools/dev.py web` serves frontend on 127.0.0.1:5173
                                and /integration/client.mjs. Accepts localhost:5173 Host header.
    ui_smoke.py                 Playwright browser smoke for the connected view (see section 7)
  backend/
    go.mod, go.sum              module kumari.local/backend; deps include pgx/v5, jsonschema/v6,
                                decimal, uuid, golang.org/x/crypto v0.40.0 (argon2; newer needs Go 1.26)
    cmd/kw/main.go              CLI: init, api, worker, sync, rotate <identity>, enroll <subject> <username>,
                                freshness <hours>
    db/
      001_core.sql, 002_runtime.sql, 003_scope.sql, 004_auth.sql,
      005_feed_state.sql, 006_verification.sql      applied in name order, tracked in public.kw_migrations
      migrate.go                embeds 0*.sql, runs each in a transaction
      check.sql                 rollback-only SQL smoke and guard test (run by scripts/test-local.py)
    api/
      target.yaml               base contract
      openapi.yaml              generated OpenAPI document
      runtime.csv               generated list of mounted operations (method, path, mode, permission)
    scripts/
      contract.py               generator (see section 5)
      test-local.py             wrapper: initdb a temp cluster, runs tests/run.py and db/check.sql (needs native PG tools)
      snapshot.mjs, mock-source.py, reference.py, xlsx-to-csv.py, setup.py, requirements.txt
    internal/service/
      service.go                App, request pipeline handle(), authenticate(), Open(), read/write plumbing
      auth.go                   sign-in: Argon2id, TOTP, sealed secrets, lockout, sessions, Enroll
      auth_test.go              RFC 6238 vectors, replay window, sealing, password hashing
      scope.go                  work-level authorisation (scopePath, requireWork, workOf, actingScope)
      worker.go                 Init (seeds pilot officers and tokens), Rotate, Step (sync worker), seedGrants
      source.go                 register ingestion (parseCSV, apply), calculate (eligibility), evaluate,
                                verification helpers, requireAuthoritative, sourceCommand
      workflow.go               claims, tasks, money (test events), command dispatch
      documents.go              artifacts, evidence, measurements (check endpoint), exports, imports
      registry.go               rules, calendars, assignments, conflicts resolution
      query.go                  read paths: works, dashboard totals, feeds, claims, tasks, audit, etc.
      planning.go, calendar.go  visit planning, working calendars
      routes.json               generated route table, embedded in the binary
      service_test.go           quantities, CSV, revision and calendar unit tests
    integration/offline.sql     schema for a future local offline cache (cache_state, work_cache, pending_intents).
                                Not used by the server or the frontend yet. Intended for the Android client.
    integration/client.mjs      shared JS client: kumari(origin, tokenProvider) with request(path,{body,key,version}),
                                changes, upload. Reused by the launcher and tests.
    tests/
      run.py                    the CI-style harness (see section 7)
      journey.py                synthetic end-to-end journey; also the verification overlay scenario
      scope.py                  work-level scope checks as the ae-pipe identity
      auth.py                   sign-in checks (enrol, wrong password/code, replay, logout, lockout)
      recovery.py               feed outage, freshness expiry, restore, rejected data
      browser.py                optional browser check (needs KW_BROWSER)
      client.mjs                JS client check
    docs/
      handbook.md, gates.md, import.md (feed rules and verification overlay), verification.md
    examples/works.csv          eight-row synthetic register (kw.csv.v1, 22 columns)
```

Note: `frontend/` was once named `Index.html` on disk. Git tracks `index.html`. A rename is still pending (section 9).

## 4. Git state

Branch `development` (current). `main` is at the baseline `671c756` and is not to be merged until the user asks. `origin` is `https://github.com/louji2308/Kumari-Works.git`. `feature/connect-dashboard` at `4aa8c11` was the frontend base.

Commits on `development` in this line of work, oldest first:

| Commit | Subject |
|---|---|
| `19ef6fa` | plan |
| `0b881f9` | frame only on desktop, full screen elsewhere |
| `14d0583` | plan decisions |
| `b754174` | connected read-only view |
| `38fabf1` | ui_smoke browser test |
| `ac794d5` | Phase 0 results, defect 4 corrected |
| `9024c2d` | work-level scope enforcement, migration 003 |
| `eb11524` | scope checks in the CI harness |
| `83107d0` | Phase 2 progress note |
| `f072207` | sign-in backend: Argon2id, TOTP, 30-day sessions, `kw enroll` |
| `30d8725` | frontend connect with username, password and code |
| `449ab5d` | feed outages degrade the register instead of conflicting it |
| `1e42b83` | doc correction: 409 for source revalidation refusals |
| `269274b` | local verification overlay, separate from source imports |

Commit after this file: the handover itself and the small dead-code cleanup (an unused import in `tests/recovery.py`).

Working tree: clean except for files listed in the final commit.

## 5. Architecture

### 5.1 Backend request path (`service.go` `handle`)

1. Route table `routes.json` (embedded) mounts each operation. In `pilot` mode only `mode=all` operations are mounted (65). In `test` mode everything is mounted (94).
2. `handle()`:
   - Writes (non-GET) need `Idempotency-Key` (UUID). Its body is hashed with `If-Match`. Replays return the stored response. A changed payload with the same key is refused.
   - Writes with `Lock` need a quoted `If-Match` (`"<version>"`), else 428.
   - Bodies are validated against the compiled JSON schema (422 on failure). Content type must be JSON (415 otherwise).
   - Opens a transaction (read-only and repeatable-read for GET).
   - `authenticate()`: bearer token lookup by SHA-256 hash in `identities` with `expires_at > now()`, active officer, unrevoked assignment, valid window. Sets the transaction setting `kw.assignment`.
   - `must(permission)`. Writes also take advisory lock 353502 and re-authenticate.
   - `clock()`: the test clock (`runtime.offset_days`) and `runtime.freshness_hours` are read here.
   - `scopePath()`: work-level authorisation (section 5.4).
   - Public operations (`x-permission: public`, currently only `/auth/login`) skip bearer and idempotency storage. Their result, including the session token, is never written to `idempotency`.
   - Errors are problem JSON (`type`, `title`, `detail`, `status`, `code`, `requestId`). Unique and serialisation violations map to 409. Missing rows map to 404.
3. Response validated against the output schema. A mismatch is a 500 and a test failure. Response schemas are strict (`additionalProperties: false`).

### 5.2 Database

- Schema `kw`. Key tables: `officers`, `assignments` (role, scope jsonb, acting flag, valid_during), `identities` (token hash, assignment, permissions, expires_at), `credentials` (sign-in: Argon2id hash, sealed TOTP, last step, failures, lock), `sources` (the register feed: status current|degraded|conflict|missing, cursor_token, complete_through, last_success, last_error_code, degraded_since), `runtime` (mode, offset_days, freshness_hours), `source_records`, `source_snapshots`, `works`, `blocks`, `agreements`, `items`, `lots`, `measurements`, `verifications`, `evidence`, `artifacts`, `claims`, `allocations`, `settlements`, `ledger`, `matches`, `decisions` (eligibility history, `current` flag), `conflicts` (jsonb refs, resolution), `tasks`, `alerts`, `jobs`, `audit`, `changes` (mobile change feed), `idempotency`.
- Append-only tables use trigger `keep_event()` (raises `append only`): `audit`, `ledger`, `matches`, and `verifications` (also TRUNCATE).
- Work-level visibility: `kw.current_assignment()`, `kw.is_district()`, `kw.visible_work(uuid)` in `003_scope.sql`. A district identity sees everything. An identity with `scope.schemes` sees works whose scheme matches. The `LOCAL-ONLY` seeded assignments are backfilled as district.

### 5.3 Register feed and eligibility

- Ingestion: `kw.csv.v1` CSV with 22 columns (`parseCSV`, `apply`). Accepted by the `sync` job (HTTPS, or `http://127.0.0.1` in test mode, or a local file) and by the test batch endpoint.
- `apply()` rules: identical rows are skipped (no refresh of freshness). A changed row needs a strictly greater revision (otherwise a data conflict). Contract fields (agreement, rate, unit, basis, block, scheme, trigger, cap) must not change without review. A future watermark is refused. The whole batch commits or rolls back.
- `Step()` (worker):
  - Fetch failure: `degrade("FEED_UNAVAILABLE")`. Register status becomes `degraded` (unless already `conflict`). Queued sync jobs fail with that code. Every work is re-evaluated. Cursor and watermark do not move. Feed failures never produce `conflict`.
  - Apply failure (rejected data): register `conflict`, every work re-evaluated, queued jobs fail with `SOURCE_REJECTED`.
  - Success: status `current`, degraded and error fields cleared, and every work re-evaluated if the status was not `current`.
- `calculate(w)` (in `source.go`) builds a decision:
  - Freshness: `fresh := now - asOf <= freshness_hours`.
  - Uncertain (suppresses current eligibility, shown as `uncertain`): status is conflict, or the register is incomplete, or the status is neither current nor degraded, or the watermark is outside the limit.
  - Provisional: status `degraded` and fresh. The state becomes `eligible_provisional` when there are no other blockers.
  - Other blockers in order: `not_due`, `measurement_pending`, `verification_pending`, `evidence_missing`, `revision_required`, `disputed`, `covered`, `reserved`, `unsupported`.
  - Quantity: `measured` is the register's measured quantity only. A local check never adds quantity. `free = measured − covered − reserved` where covered and reserved include local allocations.
  - `checked` (verification): `verifiedNow` (section 5.5), or the register's `checked` flag if the work has no local verification history.
  - Value: `gross(free, rate)` in paise. Provisional value is reported separately.
- `evaluate(w)` stores a new decision only when the input hash changes. It marks the previous one `current=false`. Disputed decisions open a conflict. Stage mapping: `eligible_provisional` maps to stage `sync`.
- Authority gate: `requireAuthoritative()` refuses (409 CONFLICT, "Source revalidation required before this step") claim reservation, submission, revision and approval unless the register status is `current`. Cancel and reject still work.
- Dashboard (`query.go`): `eligibleUnbilled` and `unbilledPaise` count only `eligible_unbilled`. `provisionalWorks` and `provisionalUnbilledPaise` count `eligible_provisional`. `uncertainWorks` counts uncertain, disputed and unsupported.
- Feed listing `/sources`: `state` is `degraded` or `conflict` first, then `stale` when the watermark is outside the limit, then the stored status. Includes `cursor` (hash of last applied file), `degradedSince`, `lastErrorCode`.

### 5.4 Work-level authorisation (`scope.go`, `003_scope.sql`)

- `scopePath(r, path)` finds the work that owns the path's IDs (`workOf`) and calls `requireWork`. Hidden works return 404 NOT_FOUND. This applies to every path with `workId`, `claimId`, `taskId`, `evidenceId`, `measurementId`, `artifactId`, `settlementId`, `alertId`, `conflictId`.
- List endpoints filter with `kw.visible_work(...)`. Payments are restricted; district-only data (suspense, unmatched) needs `kw.is_district()`.
- `actingScope(b)` inherits the base scope for acting assignments and never grants district.

### 5.5 Local verification overlay (`source.go`, `documents.go`, `006_verification.sql`)

- `POST /measurements/{id}/check` (`documents.go`) inserts an append-only row into `verifications`: measurement, work, source record, scope fingerprint, unit, verified quantity, decision (`verified` or `rejected`), evidence ids and digest, officer, reason. It no longer writes to `source_snapshots` (that was a defect; it is fixed).
- Rules: the checker must not be the person who entered the measurement. A `pending` measurement takes a check. A decided one takes a new check only if `verifiedNow` is false (stale). Accepted entries must be cumulative from zero and not below the register's measured quantity. A rejection against a register-`checked` record opens a `verification` conflict (quarantine), resolved through `/conflicts/{id}/resolve`.
- `verifiedNow(w, x, measured, measurementID)`: for each measurement's latest verification, it is current if decision is `verified`, the fingerprint (`scopeFingerprint`: code, block, scheme, agreement, unit, cap, basis) matches, the unit matches, the verified quantity equals the register's measured quantity, and `evidenceDigest` (ids, revisions, states) is unchanged.
- Measurement state mirrors the latest decision (`verified` or `rejected`). `measurements.checked_by` is the checker.

### 5.6 Sign-in (`auth.go`, `004_auth.sql`)

- `POST /api/v1/auth/login` (public). Body: `username`, `password` (12 to 1024 chars), `code` (6 digits). Response: `token` (32 random bytes, base64url) and `expiresAt` (30 days). Only the SHA-256 hash is stored, in `identities`.
- Checks, in order: account lookup (unknown users still pay the Argon2 cost and get the same 401). Lockout check (429 LOCKED, no password check while locked). Argon2id verification (time 3, 64 MiB, 2 threads). TOTP (HMAC-SHA1, 6 digits, 30 seconds, window of one step either side, must be later than the last accepted step, which blocks replay).
- Failure: increments `failures`. Five consecutive failures lock for 15 minutes. Failure is committed before the 401 is returned. Audit rows `postAuthLoginFailed`.
- Success: resets failures, sets `last_step`, chooses the officer's non-acting active assignment, inserts the identity with permissions from `credentials.permissions`. Audit `postAuthLogin`.
- The TOTP secret is sealed with AES-256-GCM. The key is `KW_SECRET_KEY` (32 random bytes, base64). Absent key means sign-in returns 503. The officer ID is the additional authenticated data.
- `kw enroll <subject> <username>` reads the password from stdin (first line), creates or replaces the credential, and prints the `otpauth://` URI once on stdout. The grant set comes from `seedGrants` or `grantsFor` (`ae-pipe` included).
- Logout: `POST /session/logout` (bearer, idempotency key, body `{"confirm":true}`) sets `expires_at = now()`.
- Seeded test tokens (`Init`, `Rotate`) still last 7 days. Only interactive sessions use 30 days.

### 5.7 Contract generation

- `scripts/contract.py` loads `api/target.yaml`, adds schemas and operations (`extra(method, path, permission, requestSchema, responseSchema, title, mode)`), adjusts summaries, and writes the three generated artifacts. It also strips `X-CSRF-Token` parameters and removes the `Idempotency-Key` requirement for `/auth/login`, whose security is `[]`.
- Do not hand-edit generated files. Run `python scripts/contract.py` from `backend/` after editing the generator or base, then commit all generated files together.
- Drift check: run the generator and confirm `git diff --quiet -- api internal/service/routes.json`.

### 5.8 Frontend (`frontend/index.html`)

- Classic inline scripts. Single `render()` switch keyed by `view.id`. `go(id, opts)` sets `view = {id, ...opts}`. Use `work` as an option key, not `id`, because `id` is reserved.
- Actions use `data-do` attributes handled by `click()`. Text uses `tr()` with the `dict` for Tamil. Helpers: `btn`, `ib`, `row`, `title`, `panel`, `message`, `empty`, `tag`, `icon`, `ask`, `err`, `redraw`, `toast`, `closeSheet`, `esc`.
- Demo mode uses embedded fixtures and browser storage (`kumari.dashboard.v3`). Demo data is never shown as connected data.
- Connected read-only module (`live`, `liveKw`, `liveError`, `liveConnectSheet`, `liveSubmit`, `liveLoad`, `liveRefresh`, `liveMore`, `liveOpenWork`, `liveFetchWork`, `liveDisconnect`, `liveBanner`, `liveMetric`, `liveWorkRow`, `liveHome`, `liveWorkView`, `liveMoney`):
  - `liveConnectSheet` shows API origin, username, password and authenticator code. `liveSubmit` posts to `/api/v1/auth/login` with `fetch`, keeps the token in memory (`live.token`), and clears the password and code fields. It then loads `me`, `dashboard` and `works?limit=25`.
  - `liveKw()` dynamically imports `/integration/client.mjs`, with the token provider reading `live.token`.
  - `liveDisconnect()` revokes the server session on a best-effort basis (`session/logout`), then clears state.
  - `liveHome()` shows totals, a provisional metric (provisional count and value, labelled "Not confirmed"), and a degraded-feed notice when any source is `degraded`. It states that confirmed bills and approvals are blocked until revalidation.
  - Money is shown in rupees with Indian grouping (paise converted for display only).
- The phone-frame media query is in the `<style>` block of `frontend/index.html`. It shows the frame only on fine-pointer, hover-capable screens at 700 px and wider.

### 5.9 Launcher and client

- `python tools/dev.py web`: serves `frontend/` on `127.0.0.1:5173` and `/integration/client.mjs`. It rejects Host headers other than `localhost:5173` or `127.0.0.1:5173`.
- The API's CORS allows one origin, set by `KW_ORIGIN` (for the browser tests, `http://localhost:5173`). Allowed headers: `Authorization, Content-Type, Idempotency-Key, If-Match`.

## 6. Environment and how to run things

Host: Windows 11, Git Bash for shell work, PowerShell available. Go is not installed on the host. Docker Desktop is available. Python 3 is installed (PyYAML present on host).

- Go work, always in a container (no host Go):
  ```
  MSYS_NO_PATHCONV=1 docker run --rm -v "C:/Users/LOUJAN B/Kumari-works/backend:/src" -w /src golang:1.25 sh -c "go vet ./... && go test -race ./..."
  ```
  `MSYS_NO_PATHCONV=1` is needed for Git Bash path conversion.
- Full backend suite on a fresh database (what was run for every change):
  1. `docker network create kw-auth-net` (once).
  2. `docker run -d --name kw-auth-pg --network kw-auth-net -e POSTGRES_PASSWORD=<random> -e POSTGRES_USER=kwtest -e POSTGRES_DB=kwtest postgres:16`. Generate the password at run time; never write it to a file in the repo.
  3. Wait for `pg_isready`.
  4. Run in `golang:1.25` on that network with the repo mounted, `KW_TEST_DATABASE_URL=postgres://kwtest:<pw>@kw-auth-pg:5432/kwtest?sslmode=disable`:
     `apt-get update && apt-get install -y python3 python3-yaml postgresql-client && go vet ./... && go test -race ./... && python3 tests/run.py && psql "$KW_TEST_DATABASE_URL" -v ON_ERROR_STOP=1 -q -f db/check.sql`
  5. Remove your own containers afterwards: `docker rm -f kw-auth-pg`, `docker network rm kw-auth-net`.
  `tests/run.py` requires a fresh database. It builds `kw`, runs `init`, `sync`, starts `kw api` on `127.0.0.1:18085`, and runs the tests in this order: `journey.py`, `scope.py`, `auth.py`, `recovery.py`, credential rotation, and `client.mjs` if node is present. It sets a random `KW_SECRET_KEY` for the run.
- Local single API for manual or browser work: same golang container pattern, with `KW_MODE=test`, `DATABASE_URL`, `KW_SECRET_KEY` (random), `KW_LISTEN=0.0.0.0:18090`, `KW_ORIGIN=http://localhost:5173`, `KW_SOURCE_URL=` (empty), `KW_SOURCE_FILE=examples/works.csv`. Run `kw init` (redirect its output; it prints seeded tokens), `kw sync`, then `kw api`. Publish port `127.0.0.1:18090`.
- Enrol a test account for the browser: `printf '%s\n' "$PW" | docker exec -i <api-container> /tmp/kw enroll col col.ui`. Keep the password and the derived TOTP secret in shell variables only. Do not echo them.
- Browser smoke: `python tools/ui_smoke.py --api http://127.0.0.1:18090 --browser "C:/Program Files/Google/Chrome/Application/chrome.exe"` with env `KW_TEST_USER`, `KW_TEST_PASSWORD`, `KW_TEST_TOTP_SECRET`. Needs the launcher running and the Playwright venv. The venv used so far is `C:/Users/LOUJAN B/AppData/Local/Temp/kw-venv` (temporary, recreate if missing: `python -m venv` then `pip install playwright`). Use `PYTHONIOENCODING=utf-8` on Windows. The `--offline-expected` flag checks the visible failure with the API stopped. Expected figures assume the un-journeyed fixture state (eight works, ₹3,75,000 eligible for KW-001 only).
- Contract regeneration: `cd backend && python scripts/contract.py` (host Python with PyYAML works).
- Structure check: `python tools/check.py` from repo root.
- Node syntax check of the frontend inline scripts: extract each `<script>` without `src` to a temp directory outside the repo and run `node --check`. Do not run untrusted code from there.
- Temporary files: `C:/Users/LOUJAN B/AppData/Local/Temp/kw-*` (logs and probes). Not in the repo. Some hold throwaway test passwords (`kw-out/`). Delete `kw-out/` when no longer needed.
- Git Bash `/tmp` is not visible to Windows Python. Pass values through shell variables or stdin, not files.

## 7. Test inventory and results at `269274b` (plus handover commit)

Run on fresh Postgres 16 and golang 1.25 containers, using the full sequence in section 6:
- `go vet ./...`: passes.
- `go test -race ./...`: passes. Includes RFC 6238 vectors, replay window, sealing, password hashing, quantities and CSV.
- `tests/run.py` passes end to end:
  - `journey.py`: all operations exercised (94 unique operations, 10 expected failures), plus the verification overlay block: unchanged-scope revision keeps a check; changed quantity needs reverification; rejection against register flag quarantined and resolved; current verification cannot be overwritten (409); two concurrent checks give one success and one 412 STALE.
  - `scope.py`: `ae-pipe` sees exactly the PIPE works. Hidden works return 404 on all paths. Payments refused.
  - `auth.py`: enrolment, unknown user and wrong password and wrong code (401), right credentials (30-day session, `/me`), replay refused, logout ends the session, five failures lock (429) and a correct sign-in is then refused.
  - `recovery.py`: outage gives `degraded` with provisional value kept apart and cursor unchanged; a seven-day clock move expires freshness and replay does not renew it; a newer revision restores confirmed eligibility; a rejected snapshot gives `conflict` and a valid one clears it; the earlier "failed source, restart, HTTP replay, no loss" check still passes.
  - Credential rotation after logout passes.
- `db/check.sql` passes, including the append-only checks for `verifications` (UPDATE, DELETE and TRUNCATE refused).
- Contract: regenerated with no drift.
- `tools/check.py`: passes (structure only).
- Browser smoke (`ui_smoke.py`) passed at `30d8725`, and again on the final backend (`269274b`), desktop 1280×800: wrong password refused visibly; correct sign-in shows ₹3,75,000 across eight works; KW-001 detail 800 verified, 500 billed, 300 free; session token and password absent from storage and page HTML; Tamil labels appear; disconnect returns to demo; no page errors. Offline mode shows a visible failure and no demo totals.

Not verified: mobile widths (375 and 390 CSS px) for the new provisional metric and degraded notice; the frame rules were checked earlier at five viewports before these changes; Tamil wording; the APK; any real TNRD connection.

## 8. What was completed (chronological summary)

1. Read the whole project (AGENTS.md, README, docs, backend code) and wrote the integration plan (`docs/INTEGRATION-PLAN.md`).
2. Phone frame only on desktop; full screen on phones and the APK, with safe-area insets.
3. Connected read-only view in the frontend, using `integration/client.mjs`. Browser smoke test added.
4. Phase 0 baseline: verified the existing backend on a fresh database. A claimed defect ("fractional paise breaks the register") was disproved and corrected in the plan.
5. Work-level scope enforcement across every read and write, with migration `003_scope.sql`, and scope tests in the harness.
6. Sign-in: username, password and authenticator app. 30-day sessions. `kw enroll`. Migration `004_auth.sql`. Frontend connect sheet updated.
7. Feed outages no longer conflict the register (defect 5 fixed). Freshness is configurable. Provisional eligibility is labelled and reported apart. Authority gate on reservations, submission, revision and approval. Migration `005_feed_state.sql`.
8. Local verification overlay (defect 6 fixed): the check no longer writes into the register; an append-only overlay with fingerprint, evidence digest and quarantine; reverification rules. Migration `006_verification.sql`.
9. Dead-code review of this work. Removed the unused `tempfile` import in `tests/recovery.py`.
10. This handover file.

Defect status (from the plan): defect 4 (one bad row blocks the batch, no row named) is fixed: the rejected batch names the failing CSV line and stores nothing. Defect 5 (feed failure marks the register conflicted) is fixed. Defect 6 (local check overwrote the authoritative snapshot) is fixed.

## 9. Remaining work, in suggested order

Each item lists the steps and where to look. Record progress in `docs/INTEGRATION-PLAN.md` as you go, and commit each task separately on `development`.

1. **Done:** the file is already `frontend/index.html` on disk and in git. **Original note:** rename `frontend/Index.html` to `frontend/index.html` on disk if the disk name differs from git. Check with `git ls-files frontend` and `ls frontend`. Then `git mv` only if needed, and commit.

2. **Done (uncommitted).** **Defect 4: batch rejection names no row.** `apply()` in `source.go` rejects the whole batch on the first failing row without naming it. Change the error path to return the row number and code (without row payload) so the operator can fix it. Add a test in `journey.py` or `recovery.py` that submits a batch with one bad row and checks the reported row. Keep the batch atomic.

3. **Sign-in hardening (optional follow-ups):** rate limit per source address; password change endpoint; a lock expiry test that does not wait 15 minutes (add a test-only clock or read `locked_until` through the test database); make the locked-account response uniform if the department prefers not to reveal account existence. Each needs a contract change and a migration if schema changes.

4. **Frontend states for the new backend:**
   - Show the per-work `eligible_provisional` state and "Not confirmed" label in the work detail, not only on the home metric.
   - Show `verification_pending` with the "Local check required again" wording and a link to the measurement check.
   - Show the session expiry date from `expiresAt`, and handle 401 by asking for sign-in again.
   - Check desktop and 375 px widths, both languages, error states, reloads and keyboard use. Commit and record the browser evidence without screenshots containing secrets.

5. **Tamil review:** have a native speaker review all `dict` entries added in this work (search for `Provisional value`, `Not confirmed`, `Username`, `Password`, `Authenticator code`, the degraded notice). Mark them reviewed in the plan.

6. **Phase 3 (writes and custody UI):** the demo UI has local write workflows. In connected mode, enable write actions only when the backend supports them. Use the existing operations for claims (`/claims`, `/claims/{id}/...`), tasks, evidence upload (`/artifacts` and chunks), and measurement check. Send `Idempotency-Key` and `If-Match`. Keep local-only buttons disabled for server records.

7. **Phase 4 (money and district views):** dashboard groups, payment matching, unmatched items. Respect district-only data (`kw.is_district()`). Use integer paise and show unknown values as unknown.

8. **Phase 5 (reviewed import UI):** `kw.csv.v1` preview and publish (`/imports`, `/imports/{id}`, publish). The preview and publish steps must use different identities (`batches` check). Show the issues list with row numbers once item 2 is done.

9. **Contract types from TNRD:** the user will send portal samples later. Design the contract-type model (types differ by portal) before coding. Do not assume fields. Store the samples as synthetic examples only.

10. **Phase 6–7 (pilot controls and notifications):** pilot mode settings, device registration (`/mobile/devices`), push delivery (currently no push provider; needs a decision), antivirus scan (not present; needs a decision).

11. **Phase 8 (Capacitor APK):** package the web app; provide `integration/client.mjs` as a local asset; keep the frame off; safe-area insets; test on an Android device or emulator; no secrets in the APK.

12. **Performance:** list queries call `kw.visible_work` per row and `calculate` per work on dashboards. Measure with a larger synthetic register before the pilot.

13. **Merge to `main`** when the user asks at the end, and only after the full harness passes on the merge result.

## 10. Known limitations and risks

- The register is one source. "Affected source scope" for a degraded feed is therefore the whole register.
- Freshness (48 hours default) and authority rules are fixed in code, except the freshness hours. They are pending TNRD and department decisions.
- Local verification contradictions between two officers at the same revision cannot arise through the API (a second check is refused while the first is current).
- The authority gate blocks reservation, submission, revision and approval. Payment matching is still allowed while degraded (it reconciles received money, it does not instruct payment). Confirm this with the department.
- Session expiry: interactive sessions 30 days; seeded test tokens 7 days.
- No real identity provider. Sign-in is local and enrolled with a CLI. Reset and recovery need a process.
- Tamil strings are provisional.
- The test journey adds data to the test database. Recovery and later steps depend on journey state; keep the relative assertions in `recovery.py`.
- Sync and freshness rely on the test clock in test mode. In pilot mode the real clock applies.
- `golang.org/x/crypto` is pinned to v0.40.0 because newer versions need Go 1.26. Upgrade the toolchain before upgrading the module.
- The docs in `backend/docs/verification.md` are a record of an earlier verification run, not a live test plan.

## 11. Things a new agent must not do

- Do not commit `.env`, tokens, passwords, TOTP secrets, `kw-out/`, or any file under the user's temp folders.
- Do not run tests against the user's running containers or any shared database.
- Do not remove Docker volumes or containers that are not yours.
- Do not merge into `main` or push without the user asking.
- Do not change applied migrations. Add a new one.
- Do not hand-edit generated contract files.
- Do not add dead code, unused imports, or placeholder endpoints.
- Do not show demo fixtures as connected data.

## 12. Quick start for the next agent

1. Read this file, `AGENTS.md`, and `docs/INTEGRATION-PLAN.md`.
2. `git status` and `git log --oneline -15` on `development`.
3. Run the structure check and the full suite on a fresh database (section 6). Confirm it passes before any change.
4. Pick the next item in section 9 and write the plan into `docs/INTEGRATION-PLAN.md` before editing.
5. After each task: run the relevant tests, regenerate the contract if the API changed, commit with the `Co-Authored-By` line, and update this file.
