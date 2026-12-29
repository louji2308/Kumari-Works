# Phases 3–8 · plan, contracts and synchronisation

Status: plan written after reading `backend/api/openapi.yaml`, `backend/api/runtime.csv`, `backend/internal/service/workflow.go`, `source.go`, `documents.go`, `service.go` and `backend/integration/client.mjs`. Facts below were checked in those files. Update the status column as tasks land.

## 0. Operating rules for this run

- Branch `development`. One commit per completed task. Commit messages have no `Co-Authored-By` line (user instruction, overrides the default attribution).
- No push, no merge to `main`, no publication.
- Synthetic data and test identities only. Never read or print `backend/.env` or enrolment secrets. Enrolment output goes to a temp file outside the repo and is deleted after use.
- Never point tests at a shared database. Use disposable PostgreSQL containers and the `kw-verify` scripts.
- Do not touch `kumari-works-dev-*` or `golden-hour-osrm-1` / `gh-osrm`.
- Generated contract files (`api/openapi.yaml`, `api/runtime.csv`, `internal/service/routes.json`) change only through `backend/scripts/contract.py`. Applied migrations are never edited; new ones are numbered.
- Money stays in integer paise. Quantities are exact decimal strings.
- Tamil and English both keep working. Demo mode keeps working and stays labelled as demo.

## 1. Feasibility by phase (what can honestly be completed here)

| Phase | Scope | Achievable here | Blocker |
|---|---|---|---|
| 3 Writes and custody | claims, tasks, measurements, evidence in the connected UI | Yes. All operations already exist in the API; no contract change planned. | None for the code. Multi-identity test needs enrolled test accounts per role. |
| 4 Money, district, alerts | settlements, receipts, unmatched, matches, district totals, alerts, visits, interventions, exports | Yes, read views plus the existing write operations. | None for the code. Department decides how district totals are labelled. |
| 5 Reviewed import UI | stage CSV, preview issues, commit by a different user with matching checksum | Yes. The publisher and checksum rule is enforced in `source.go:375`. | None for the code. Needs a second enrolled test identity. |
| 6 Contract types and evaluators | typed model, multi-item BOQ, milestone/advance/retention/monthly/service evaluators, packages | **Not started.** Needs department-approved rules, hand-calculated fixtures and TNRD samples. Current code: one BOQ item per claim (`workflow.go:45`), one work per claim (`workflow.go:38`). | Department rule approval and TNRD samples. Writing these without them would invent legal rules. |
| 7 Pilot controls | real sign-in, scan, push, reconciliation, backup rehearsal, monitoring | Partly. Decisions and owners are needed first. | Owner for OIDC or pilot identity; antivirus product; push provider; source choice. |
| 8 Capacitor APK | package the web app and client as local assets, offline cache, durable upload | Scaffold and build possible if an Android SDK can be installed. Device test needs a physical Android phone. | Android SDK is not installed (`C:\Android\sdk` missing). A device is needed for the device checks. |

Phases 6 and 7 are not coded in this run. The reasons are in section 6.

## 2. Synchronisation model

- **One writer per file at a time.** `frontend/index.html` is a single 1.7k-line file with embedded fonts. Parallel agents editing it would conflict, so UI tasks run one after another.
- **Backend tasks** touch separate Go files (`workflow.go`, `source.go`, `documents.go`) only where needed. Phase 3–5 need no backend change. If one is found, it goes through `contract.py` as the first step of that task.
- **Phase 8 scaffold** lives in a new `mobile/` directory and reads the final `frontend/index.html` and `backend/integration/client.mjs` by copy. It can run in a separate git worktree in parallel with UI work, but only after T3 is committed, so it copies the final file.
- **Gate between tasks:** `python tools/check.py`, `node --check` on the inline scripts, and the browser script for that task, before the commit.
- **Gate at the end of each phase:** the full suite in a disposable container (`kw-verify/suite.sh`) and the browser run (`kw-verify/ui/run_ui.sh`), then a phase report.

## 3. Shared contracts used by every write

These come from `backend/api/openapi.yaml` and the handlers.

- Headers: `Authorization: Bearer <token>`; `Idempotency-Key: <UUID>` on every POST, PUT; `If-Match: "<version>"` (quoted) on every command against a record that has a `version`.
- Client: `liveSDK.kumari(origin, tokenProvider).request(path, {body, key, version})` from `/integration/client.mjs`. It already sets the headers.
- Retry rule (AGENTS.md): a retry of the same action reuses the same key and the exact same body. The UI keeps `{key, method, path, body, version}` in memory per pending action and drops it on success or on a definitive refusal.
- Errors the UI must show (from `service.go`):
  - `412 STALE`: reload the record, show which fields changed (stage, phase, state, owner, version), keep the user's draft if it is still valid, and ask them to act again.
  - `428 VERSION_REQUIRED`: a client bug; show a generic error and log the request ID.
  - `409 CONFLICT` / `REFRESH` (for example "Waiting for reassessment"): show the message and reload.
  - `403`: show "not permitted for your role".
  - `404`: show "not found or not in your scope"; never reveal existence.
  - `422`: show the server message (for example "Wrong custodian", "Task not open") as text.
  - Network failure after send: the key stays pending; show "Result unknown. Retry will not duplicate it." and retry with the same key.
- Server authority: `allowedActions` is always `[]` on works, claims and tasks (`query.go:10,11,51`), so the server gives no hints. The UI decides buttons from the record state, the task owner (`ownerAssignmentId` or `recipientId` in `me.assignmentIds`) and the viewer's `permissions`. The server still enforces every rule, so the button list is a convenience, never the control.

## 4. Operations by task

### Claims (`workflow.go:32–118`)
- Create: `POST /claims` body `Draft` = `{decisionIds[1..500] uuid, billType part|final|advance|retention|service, lines[1] {lotId uuid, qty exact string}, evidenceIds[], payeeRef}`. Only one work, one line, and the line must match the eligibility lot with `qty <= freeQty`. A `final` claim must cover the whole remainder.
- Submit: `POST /claims/{id}/submit` body `Action` = `{reasonCode, note, evidenceIds?}`; needs phase `draft`, stage `draft`.
- Revise: `POST /claims/{id}/revise` body `Draft`; only when returned; same scope and payee and bill type.
- Cancel: `POST /claims/{id}/cancel` body `Action`; phase `draft` or `returned`.
- Reject: `POST /claims/{id}/reject` body `Action`; approver only, stage `approve`.
- Approve: `POST /claims/{id}/approve` body `{taskId, evidenceIds[], reason}`; approver must not be the creator.
- Read: `GET /claims`, `GET /claims/{id}`, `GET /claims/{id}/history`.

### Tasks (`workflow.go:119–206`)
- Dispatch `{destinationAssignmentId, reason}`, acknowledge `Action`, inspect `{visitAt, evidenceIds[], accepted, remarks}`, scrutinise `{revision, evidenceIds[]}`, return `{defects[1..500] {field, reason, evidenceId?}, revision}`, hold `{reasonCode, reviewAt (future), note}`, resume `Action`, transfer `{assignmentId, orderRef, reason}`, notes `Action`, resolve `Action` (local follow-ups only).
- Stage flow: draft (prep) → submit → inspection (aee) → accept → review (review) → scrutinise → approve (bdo) → approve or reject → credit (acc).
- Every action except acknowledge, notes, transfer, resume, reminders and escalations requires the caller to own the task.

### Measurements (`MeasurementInput`, `postMeasurementsMeasurementidCheckBody`)
- Enter: `POST /measurements` with `workId, itemId, bookRef, page, fromQty, toQty, unit, measuredAt, evidenceIds[]`. Quantities match `^(0|[1-9][0-9]{0,11})(\.[0-9]{1,6})?$`.
- Independent check: `POST /measurements/{id}/check` `{accept, reason, evidenceIds[]}`; the checker must be a different identity from the one who entered it (check in `documents.go`).

### Evidence (`documents.go`, `postEvidenceBody`)
- Reserve: `POST /artifacts` `Upload` = `{kind evidence|import|policy, fileName, mime, bytes, sha256 hex64, workId?}`; mime is one of `application/json`, `application/pdf`, `image/jpeg`, `image/png`, `text/csv`.
- Upload: chunked `POST /artifacts/{id}/chunks` `{offset, data(base64)}` with a key per offset; the client's `upload()` already does this and resumes from `receivedBytes`. Completion verifies sha256.
- Link: `POST /evidence` `{workId, kind, artifactId, claimId?, itemId?, supersedesId?, capture?}`. The artifact must have `metadata.workId`, `kind=evidence`, and must not be linked yet.
- Review: `POST /evidence/{id}/review` `{accept, reason}`; needs `qc` and a pending item; the uploader cannot review (`documents.go:107`).
- Minimum evidence: inspection, scrutiny, approval and measurement checks each require at least one accepted evidence ID (`minItems: 1`). Submit, cancel and notes accept none.
- Pilot mode refuses uploads (`documents.go:55`) until antivirus integration is approved. Test mode accepts JPEG, PNG and PDF whose content signature matches the declared type.

### Imports (Phase 5, `source.go:166–382`)
- Stage: `POST /imports` (202, returns a job with a batch). Preview issues: `GET /imports/{id}`, `GET /imports/{id}/issues`.
- Commit: `POST /imports/{id}/commit` with `If-Match` and `{checksum}`; the checksum must equal the staged batch and the publisher must differ from the stager.

### Money, district and alerts (Phase 4)
- `GET /payments`, `GET /claims/{id}/settlement`, `GET /claims/{id}/receipt`, `GET /claims/{id}/transactions`, `GET /payments/unmatched`, `POST /payments/{settlementId}/matches` `{eventId, evidenceId, amountPaise, reason}` with `If-Match`. Matching is `acc` only.
- `GET /dashboard` for district totals. The UI shows delayed works, overdue claims and overdue tasks side by side, never summed.
- `GET /alerts`, `POST /alerts/{id}/acknowledge` (`If-Match`), `POST /alerts/{id}/resolve` (`If-Match`).
- `POST /visits/preview`, `GET /visits/{planId}`, `POST /visits/{planId}/publish`; `POST /interventions/preview`, `GET /interventions/{impactId}`.
- Export: `POST /exports` returns a job; poll `GET /jobs/{jobId}`.

## 5. Task list

Each task: change, files, acceptance test, commit.

**T0 · Write infrastructure (frontend)** · `frontend/index.html` (live module only)
- Pending-action store: `{key, method, path, body, version}`; key from `crypto.randomUUID()`; same key for a retry; cleared on success or definitive refusal.
- `liveCommand(path, body, version)` built on `liveKw()`; maps errors per section 3.
- Acceptance: unit-style check in the browser script: a retry sends the same key and body; a 412 reloads and shows the changed field.
- Commit: `frontend: connected write plumbing with retry keys and stale-version handling`.

**T3.1 · Claim create and read** · frontend live work view
- "Create claim" sheet opened from an eligible work: decision ID from eligibility, bill type, one line (lot ID, qty ≤ free), payee reference, evidence IDs. Validation messages in both languages. Shows the server's refusal text.
- Acceptance: create succeeds for KW-001 with 800 m checked → draft; a second identical click with the same key does not create a second claim; a refresh before submit gives 412.
- Commit: `frontend: create a draft claim from eligibility`.

**T3.2 · Claim workflow actions** · frontend claim view
- Buttons shown from owner and phase: submit, revise (when returned), cancel, reject, approve (with a task ID and evidence). Each sends `If-Match` from the loaded version.
- Acceptance: creator cannot approve (shows the server refusal); cancel releases the held allocation (register shows it free again).
- Commit: `frontend: claim submit, revise, cancel, reject and approve`.

**T3.3 · Task queue and actions** · frontend tasks list and task view
- Queue from `GET /tasks` (owner, status, age, stage). Actions: dispatch, acknowledge, inspect, scrutinise, return (defects list), hold (review date future), resume, transfer, notes, resolve (local only).
- Acceptance: a non-owner gets a clear "not your task" message; a held task shows its review date and resumes without resetting age.
- Commit: `frontend: task queue and custody actions`.

**T3.4 · Measurements** · frontend work view
- Enter measurement (book, page, from/to, unit, date, evidence). Independent check by a different identity: accept or reject with a reason.
- Acceptance: the entering identity cannot check its own measurement; the register shows the verified quantity only after acceptance.
- Commit: `frontend: measurement entry and independent check`.

**T3.5 · Evidence upload** · frontend evidence panel
- Pick a file (≤ the size the server allows), compute SHA-256 in the browser, reserve, upload chunks with resume, link to the work, then request review. Uploads show progress; a failed upload can resume by offset.
- Acceptance: an interrupted upload resumes from `receivedBytes`; a bad hash is refused; the link is refused if already linked.
- Commit: `frontend: evidence upload with resumable chunks and review`.

**T3.6 · Phase 3 browser test** · `tools/ui_phase3.py` (new, Playwright)
- Six enrolled test identities on the disposable API: `prep` (upload, draft, submit), `qc` (evidence review), `aee` (inspection), `review` (scrutiny), `bdo` (approval), `acc` (no write rights). The journey: upload → QC accepts → draft → submit → inspection → scrutiny → approval. Checks: stale version in two tabs (412), duplicate click with same key (one claim), wrong role refusal, reversal does not restore billable quantity (the register shows the same free quantity).
- Commit: `tools: browser test for the connected claim journey`.
- Backend side: confirm the existing `tests/journey.py` already covers these operations. Add a case only if a gap is found, and then through `contract.py`.

**T4.1 · Money views** · `/payments`, settlement, receipt, transactions, unmatched, matches (acc only).
**T4.2 · District view** · dashboard counts side by side, never summed; stale and incomplete records labelled.
**T4.3 · Alerts and planning** · alert acknowledge and resolve; visit preview and publish; intervention preview.
**T4.4 · Exports** · create export, poll job, show result ID.
Each one commits separately with its own browser check.

**T5.1 · Import preview** · stage a CSV (synthetic file, `kw.csv.v1`), show row issues with row numbers (from `/imports/{id}/issues`, the batch rejection text from T done earlier).
**T5.2 · Import commit by a different user** · commit with the checksum; the stager sees "Different publisher required"; the publisher commits; repeat import creates no duplicate.
Browser check uses two identities. Commit each separately.

**T8 · Capacitor APK** (separate `mobile/` directory)
- Install Capacitor via npm (npm is currently blocked in this shell by a wrapper; run the npm CLI directly or resolve the wrapper first).
- Copy `frontend/index.html` and `backend/integration/client.mjs` as local assets. Keep the phone frame off. No secrets in the APK.
- Install an Android SDK (command-line tools, platform, build tools) into `C:\Android\sdk`, then `./gradlew assembleDebug`. Needs internet access and disk space.
- Device checks (interruption, offline retry, account isolation, logout wipe) need a physical phone; they are reported as not verified until someone runs them.
- Commit the scaffold and the build script; the APK file itself is not committed.

## 6. Blocked items (not coded in this run)

- **Phase 6 (contract types and evaluators):** requires department approval of each rule (milestone, advance, retention, monthly, service), hand-calculated fixtures, and the TNRD portal samples. Without them the code would invent legal rules. Owner to answer: which rule to approve first, and who signs the fixtures.
- **Phase 7 (pilot controls):** needs named owners and decisions: identity provider (departmental OIDC or a pilot-only local identity), antivirus product, push provider or no push, approved source (TNRD or other), backup and restore rehearsal owner.
- **Tamil review** of the new strings (state labels, session messages, write labels) by a native speaker.
- **Physical Android device** for T8 device checks.

## 7. Decisions I made (change any of them)

1. No backend contract change for Phases 3–5; the existing operations are enough.
2. Commit per task on `development`, no co-author line, no push.
3. The UI shows write buttons from owner and phase; the server enforces the rules.
4. Frontend tasks run one at a time; the Phase 8 scaffold may run in a separate worktree after T3.
5. Phase 6 and Phase 7 are reported as blocked rather than approximated.
