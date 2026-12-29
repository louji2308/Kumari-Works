# Handover · Kumari Works (KKH-35 road and works billing and monitoring)

Written at the end of the Phases 3–8 session on 29 Dec 2026, replacing the previous handover. Read this file first, then `AGENTS.md`, then `docs/PHASES-3-8-PLAN.md` (contracts and task list), then `docs/INTEGRATION-PLAN.md` (plan, decisions and progress log). Do not trust any statement here over the code: check `git status`, `git log` and the tests before acting.

## 1. Why this handover exists

The user asked for Phases 3 to 8 to be completed end to end, with a commit per finished task and no co-author line. Phase 3 is complete. Phase 5 is partly built and has one uncommitted backend fix and an uncommitted frontend change. Phases 4 and 8 have not been started in code. Phases 6 and 7 are blocked on decisions and data only the user or the department can provide. The user then asked for this handover and stopped work at the end of the current background run. Nothing is running now.

## 2. Repository state at handover

- Repository: `C:\Users\LOUJAN B\Kumari-works`. Branch: `development`. Main branch `main` is untouched; do not merge without the user asking.
- Remote: nothing pushed in this session. Do not push without a request.
- Working tree (uncommitted, must be reviewed before committing):
  - `backend/internal/service/source.go`: three changes (see section 5.3). Backend suite passes with them.
  - `frontend/index.html`: import screens (stage, batch view, publish), "Imports" button on the connected home, and `issues?limit=100` (the server caps `limit` at 100).
  - `tools/ui_import.py` (new, untracked): import browser test.
- Recent commits, newest first:
  - `a1945e8` frontend: measurement entry and independent check (Phase 3 complete)
  - `e445646` frontend: connected claim, task and evidence writes (Phase 3, part)
  - `608898a` docs: plan and contracts for phases 3 to 8
  - `9ae6c9d` docs: record defect 4 fix and frontend state progress
  - `24aa663` frontend: connected-state handling for session, refresh and provisional
  - `2a3d2cf` backend: name the failing CSV row in a rejected batch
  - `5cc1fcf` docs: handover for the next agent (previous session); remove unused import in recovery test
  - `269274b` backend: local verification overlay, separate from source imports
- Commit attribution: the user said commits should carry no `Co-Authored-By` line. All commits in this session follow that. Do not add one.

## 3. Instructions the user gave (verbatim intent)

1. Read the whole project (AGENTS.md, README, docs, backend Go, SQL, tests, scripts, frontend), then `docs/HANDOVER.md`, then work through the remaining items one by one, completely. Work carefully, make no mistakes, ask if unsure.
2. Commit whenever a task is complete. No co-author line. Continue without asking for approval at each step.
3. Phases 3 to 8 are to be done at a stretch, in parallel if it is best with synchronisation. Plan properly: define contracts, what to work on and where, then complete through Phase 8 and report.
4. "Once you completed phase 3 completely end to end, let me know." (Done; reported.)
5. At the end: stop when the current run finishes, erase the existing handover and rewrite it completely, with everything the next session needs: what is known, what was completed by this session and the previous one, what is in progress, why the next session must start, the instructions, and all details.

Standing rules from `AGENTS.md` and the project (still binding):
- Synthetic data and test identities only. Never read or print `backend/.env`, enrolment secrets, passwords, session tokens or TOTP secrets. Test scripts take them from environment variables only.
- Never point tests at a shared database. Use disposable PostgreSQL containers.
- Do not touch the user's running containers: `kumari-works-dev-api-1`, `kumari-works-dev-worker-1`, `kumari-works-dev-db-1`, `kumari-works-dev-initialize-1`, `golden-hour-osrm-1`, `gh-osrm`. Do not remove volumes.
- Generated contract files (`backend/api/openapi.yaml`, `backend/api/runtime.csv`, `backend/internal/service/routes.json`) change only through `backend/scripts/contract.py`, with `backend/api/target.yaml` as the base. Applied migrations are never edited; add numbered ones.
- Money in integer paise. Quantities as exact decimal strings. Tamil and English both keep working. Demo mode keeps working and stays labelled as demo.
- Connected mode: server is authoritative; API UUIDs are identifiers; never show fixtures on API failure.
- Validation: `python tools/check.py` from the repo root; Go checks in `backend` with `go vet ./...` and `go test -race ./...`.
- Hard-to-reverse or outward-facing actions (push, publish, merge, deleting data) need the user's confirmation.

## 4. What the previous session completed (before this session)

From the previous handover and `docs/INTEGRATION-PLAN.md`:
- Read the project and wrote the integration plan.
- Phone frame only on desktop-width fine-pointer screens; full screen on phones.
- Connected read-only view in `frontend/index.html`, using `backend/integration/client.mjs` through `/integration/client.mjs`.
- Phase 0 baseline; "fractional paise breaks the register" was disproved and corrected in the plan.
- Work-level scope in every read and write (`backend/db/003_scope.sql`, `internal/service/scope.go`), tests in `tests/scope.py`.
- Sign-in with username, password and authenticator code (Argon2id, TOTP RFC 6238, lockout after 5 failures for 15 minutes, 30-day sessions, `kw enroll`), migration `004_auth.sql`.
- Feed outages no longer conflict the register (defect 5); freshness configurable; provisional eligibility labelled; migration `005_feed_state.sql`.
- Local verification overlay (defect 6), migration `006_verification.sql`.
- Browser smoke `tools/ui_smoke.py` against a disposable API.

## 5. What this session completed

### 5.1 Commits
- `2a3d2cf` backend: rejected CSV batch names the failing CSV line; nothing is stored; row contents are not echoed. Defect 4 fixed. `TestRejectedRowIsNamed` and `tests/recovery.py` cover it.
- `24aa663` frontend: session expiry asks for sign-in again and drops the token; a failed refresh shows its error on the open work; provisional eligibility labelled "Provisional value / Not confirmed"; `tools/ui_smoke.py` gained provisional, width and expired-session checks.
- `9ae6c9d`, `608898a`: documentation (progress log, plan).
- `e445646` Phase 3, part: connected write plumbing (retry keys, stale-version handling), draft claim creation, claim submit/revise/cancel/reject/approve, task queue and custody actions, evidence upload with resumable chunks and QC review.
- `a1945e8` Phase 3, complete: measurement entry and independent check.

### 5.2 Phase 3 result (complete)
- Screens in `frontend/index.html`, live module (`live`, `liveSDK`, `liveWrite`, `liveCommit`, `liveClaimVerb`, `liveTaskVerb`, `liveEvReview`, `liveMeasCheck`, and related functions). Buttons are shown from record state, task ownership (`me.assignmentIds`) and viewer permissions (`me.permissions`). The server enforces every rule.
- Retry rule: one Idempotency-Key per action; a resend of the same action with the same body reuses the key. A 412 reloads the record and reports the changed fields.
- Browser test `tools/ui_journey.py`, seven identities (`prep`, `qc`, `aee`, `review`, `bdo`, `acc`, `ae`). Last result: 17 of 17 PASS on a disposable API. It covers: upload by prep and refusal of self-review; QC acceptance; double click creates one claim; stale task version refused with message; dropped connection retried with the same key and body; prep cannot submit twice; inspection; scrutiny; approval by a different officer; acc sees no write button; measurement recorded by ae, not checked by ae, checked by aee.
- Regression: `tools/ui_smoke.py` desktop 14/14, phone 14/14, offline 2/2, provisional 3/3 (after measurement commit).

### 5.3 Uncommitted backend fixes (Phase 5 work, found by the import test)
In `backend/internal/service/source.go`:
1. Staging an identical file (`on conflict(source_id,checksum)`) now sets `artifact_id=coalesce(batches.artifact_id, excluded.artifact_id)`. Before, the existing batch had no artifact, `GET /imports/{id}` filters `artifact_id is not null`, and staging returned a batch the page could not read (404).
2. `apply()` now inserts `summary` with `rows` for committed batches (the `on conflict` keeps an existing summary). Before, the summary was null and the batch read failed the output schema (`validRows` required integer), giving a 500.
3. The insert column list was fixed to include `summary`. My first version of this change had a missing column and broke the sync (the suite caught it).

Verification of these: `bash suite.sh` (fresh PostgreSQL 16 container; `go vet`, `go test -race`, `tests/run.py`, `db/check.sql`) ended with `SUITE-PASS` on the final code. Log: `C:/Users/LOUJAN B/AppData/Local/Temp/kw-verify/suite.log`.

### 5.4 Import browser test, status: FAILING at step 1 (test design, not product)
- `tools/ui_import.py` uses `data` (stages, cannot publish) and `pd` (publishes). It stages `backend/examples/works.csv`.
- Failure: the staged batch came back already `committed`, because the API's boot-time `kw sync` published the same CSV. The response is correct (idempotent). The test expected a `preview` batch.
- Fix to make (next session): stage a CSV that is not yet committed, for example `works.csv` with one additional synthetic row (unique work code, valid revision), built in the test from the repo's header. Keep the repeat-import check as is. Also keep the check that a stager sees no publish button.
- After the fix: run `bash "C:/Users/LOUJAN B/AppData/Local/Temp/kw-verify/ui/run_import.sh"`, read its output, then commit the backend fix, `frontend/index.html` import screens and `tools/ui_import.py` as separate commits, no co-author line.

### 5.5 Other findings (verified in code)
- `allowedActions` is always `[]` in responses (`query.go:10,11,51`). The UI must not rely on it.
- The list `limit` maximum is 100 (`query.go:39`). A larger value returns "Invalid page".
- Inspection, scrutiny, approval and measurement checks each require at least one accepted evidence ID (`minItems: 1`).
- Evidence review: needs `qc`, the item must be `pending`, and the reviewer must not be the uploader (`documents.go:107`).
- Measurement check: the checker must not be the recorder (`documents.go:137`). Acceptance requires `fromQty` "0" and `toQty` ≥ the register's measured quantity (cumulative only).
- Evidence uploads are refused in pilot mode ("Pilot evidence uploads disabled until antivirus integration"); test mode accepts JPEG, PNG and PDF whose signature matches the declared type.
- Import publish: requires state `preview`, a matching checksum, and a publisher different from the stager (`source.go`, around line 375).
- Seeded subjects and permissions (`backend/internal/service/worker.go`, `seedGrants`): `prep` (prepare, act, receive, upload, evidence), `ae` (measure, evidence, upload, act, receive), `aee` (inspect, check, plan, act, receive), `qc` (qc, notify, act, receive), `review` (scrutinise, act, receive), `bdo` (approve, act, receive, refer), `acc` (reconcile, finance, act, receive, export), `data` (source_read, receive, ingest, upload, admin_read, test, policy, evaluate), `pd` (source_read, receive, act, assign, refer, audit, plan, finance, export, notify, publish, admin_read, policy_review, delegate). The alternate prep identity is a second `prep` with `acting=true`.

## 6. Phase status

| Phase | Status | Notes |
|---|---|---|
| 3 Writes and custody | Complete (committed) | See 5.2. Two plan items are narrower than written: "two tabs" is a stale version from the API, not two browser tabs; "wrong role" is shown as no button, not as the server's 403. "Reversal never restores billable quantity" is not tested; it belongs to Phase 4. |
| 4 Money, district, alerts | Not started in code | Read views for settlement, receipt, transactions, unmatched, matches (acc only); alerts acknowledge and resolve; visit and intervention preview and publish; exports via job polling. District totals are already on the connected home and are not summed. |
| 5 Reviewed import UI | Partly built, uncommitted | Stage, batch view with issues (row numbers), publish by a different officer with checksum. Backend fixes in 5.3. Import test failing at step 1 (5.4). Repeat-import check to be verified. |
| 6 Contract types and evaluators | Blocked | Needs department-approved rules (milestone, advance, retention, monthly, service), hand-calculated fixtures and TNRD portal samples. Current code: one work and one BOQ line per claim (`workflow.go:38,45`). Do not invent rules. |
| 7 Pilot controls | Blocked | Needs owners and decisions: identity provider (departmental OIDC or pilot-only local identity); antivirus product (pilot upload is refused until then); push provider or no push; approved source (TNRD or other); backup and restore rehearsal owner; monitoring. |
| 8 Capacitor APK | Not started | Android SDK is not installed: `C:\Android\sdk` does not exist. `ANDROID_HOME` points there. Android Studio is installed (`C:\Program Files\Android\Android Studio`, bundled JDK at `jbr\bin\java.exe`). npm and npx are blocked by an environment wrapper in this shell (message: "NVM blocked package-manager execution..."); run the npm CLI directly or resolve the wrapper. A physical Android device is needed for the device checks. The APK file itself must not be committed. |

Tamil review of new English-only strings (state labels, session messages, write labels, import and evidence labels) is still needed from a native speaker.

## 7. Plan documents and contracts

- `docs/PHASES-3-8-PLAN.md`: feasibility table, synchronisation model, shared contracts (headers, retries, error mapping: 412 STALE reloads; 428 is a client bug; 409 and REFRESH show the message; 403 "not permitted"; 404 "not found or not in your scope"; 422 shows the server text; a network failure after send is "result unknown" and resends the same key), operation list per task, task list T0 to T8, blocked items, and decisions made.
- Corrections already made to that plan: `allowedActions` is empty; evidence minimums; pilot upload refusal; QC identity.
- Synchronisation decision: frontend tasks run one at a time because `frontend/index.html` is a single file. Phase 8 scaffold may run in a separate worktree after the frontend is final. Parallel agents were not used for the single-file UI work.

## 8. Test harness (all outside the repo unless noted)

Location of scripts: `C:/Users/LOUJAN B/AppData/Local/Temp/kw-verify/` (not in the repo; contains no secrets after each run, but enrolment logs and debug output may hold test data).
- `suite.sh`: full backend suite on a fresh PostgreSQL 16 container. Writes `suite.log`. Last result: `SUITE-PASS`.
- `extract_check.py <index.html> <dir>`: extracts inline scripts from `frontend/index.html` and runs `node --check`. Last result: 6 of 6 OK.
- `ui/run_ui.sh`: disposable API on `127.0.0.1:18090` with `KW_ORIGIN=http://localhost:5173`, enrols `col.ui`, starts `python tools/dev.py web`, runs `tools/ui_smoke.py` (desktop, phone, offline, degraded, provisional, restore). Output: `ui/*.log`, `ui/run_ui.out`.
- `ui/run_journey.sh`: same disposable pattern; enrols seven identities; runs `tools/ui_journey.py`. Output: `ui/run_journey.out`, `ui/journey.log`.
- `ui/run_import.sh`: enrols `data` and `pd`; runs `tools/ui_import.py`. Output: `ui/run_import.out`.
- `ui/api_debug.py` and `ui/run_api_debug.sh`: one-off reproduction of the import API sequence. Safe to delete; not needed.

Each run creates its own containers (`kw-jr-*`, `kw-imp-*`, `kw-ui-*`, `kw-dbg-*`) and removes them in a trap. Check with `docker ps -a` that none remain.

Environment facts:
- Go is not installed on the host; use the `golang:1.25` Docker image.
- Git Bash needs `export MSYS_NO_PATHCONV=1` before `docker -v` or `-w` with `/src` (otherwise paths are rewritten).
- Playwright is in the venv `C:/Users/LOUJAN B/AppData/Local/Temp/kw-venv/Scripts/python.exe`. Chrome is at `C:/Program Files/Google/Chrome/Application/chrome.exe`.
- Host Python is 3.11 at `C:\Program Files\Python311\python.exe`. Node v24 is present.
- Docker 29.10 is running. The user's `kumari-works-dev-*` stack is up on port 8080.
- TOTP codes are single-use per 30-second step per account. Each identity signs in once per run.
- Port 5173 is the frontend launcher; 18090 is the disposable API. Stop only processes you started (the launcher is `python tools/dev.py web`, started by the scripts).

## 9. Known limits (true now)

- No real TNRD connection. Sign-in is local (password plus authenticator code), not the department's identity system.
- No push delivery and no antivirus scan. Pilot evidence upload is refused.
- Legal rules, escalation thresholds and approval bands are scenario values until the department approves them.
- Accounts are local simulations. Nothing sends money or issues a government receipt.
- Register cannot prove completeness from a successful HTTP response.
- Claims and tasks: one work and one BOQ line per claim (profile limit, `workflow.go:38,45`).
- `reasonCode` values in action bodies are UI constants (`SUBMIT`, `CANCEL`, `REJECT`, `APPROVE`, `RECEIPT`, `HOLD`, `RESUME`, `NOTE`, `RESOLVED`). The API does not validate a list.
- Date and time inputs are read as Asia/Kolkata (IST).

## 10. Next steps, in order

1. Read `AGENTS.md`, this file, `docs/PHASES-3-8-PLAN.md`, `docs/INTEGRATION-PLAN.md`. Run `git status` and `git log --oneline -8` on `development`.
2. Run `python tools/check.py` from the repo root. Run `bash suite.sh` if backend files change.
3. Phase 5: fix the import test (5.4), run `run_import.sh` until it passes, then commit the backend fix, the import screens and `tools/ui_import.py` as separate commits (no co-author line). Repeat-import behaviour is part of the test.
4. Phase 4: money and reversal views, district view labels, alerts acknowledge and resolve, visit and intervention preview, export with job polling. Add a browser test per area. Commit each. Test the reversal rule: a reversal does not restore billable quantity.
5. Phase 8: follow `docs/PHASE-8-PLAN.md` (current state, decisions D1–D8, work breakdown T8.0–T8.9, exit checks). First get the answers to its section 8 questions. Then decide the Android SDK install (download needs internet and disk space). Scaffold Capacitor in a `mobile/` directory, copy `frontend/index.html` and `backend/integration/client.mjs` as local assets, keep the phone frame off, no secrets in the APK. Device checks need a physical phone; report them as not verified until run.
6. Phases 6 and 7: do not start until the user answers the questions in section 6.
7. Tamil review: ask the user for a native-speaker review of the new English strings.
8. At each phase end: report what changed, what was run, the results, and what was not verified.

## 11. Questions the user must answer (not decided by the agent)

- Phase 6: which department rule to approve first (milestone, advance, retention, monthly or service), who signs the hand-calculated fixtures, and whether TNRD portal samples will be provided.
- Phase 7: identity provider (departmental OIDC or pilot-only local identity), antivirus product (or confirm evidence stays refused), push provider or none, approved source, owners for backup rehearsal and monitoring.
- Phase 8: permission to install the Android SDK, and a physical Android device for the device checks.
- Whether to commit the current uncommitted work now (backend fix and import screens), or wait for the import test to pass first.
- Tamil review: who will review the new strings.

## 12. Things that must not be done

- Do not push, merge to `main`, or publish without the user's request.
- Do not add a co-author line to commits.
- Do not print or store secrets, passwords, TOTP secrets, session tokens or `backend/.env` contents.
- Do not change applied migrations; do not hand-edit generated contract files.
- Do not touch the user's running `kumari-works-dev-*` containers or the `golden-hour` containers.
- Do not run tests against a shared database.
