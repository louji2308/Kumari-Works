# Kumari Works · end-to-end integration plan

Status: planning document. No application code was changed to produce it. Written after reading AGENTS.md, README.md, docs/NEXT.md, all backend docs (handbook, gates, import, verification, README), the Go service code (service, source, query, workflow, documents, registry, worker, planning, calendar), db/001_core.sql and 002_runtime.sql, the JS client, tools/dev.py and tools/check.py, both frontend versions, and (via a subagent) the two PDFs and the scenario file.

## 1. Verified current state

| Area | Fact | Where |
|---|---|---|
| Git | Only change: `frontend/index.html` modified (uncommitted). Latest commit `671c756 Baseline frontend and backend v0.2`. | `git status` |
| Frontend on disk vs git | Disk file is `Index.html`; git tracks `frontend/index.html`. Works on Windows (case-insensitive); will break on Linux/CI. Needs a deliberate rename before commit. | `git ls-files frontend` |
| Two frontend versions | **Committed (HEAD)**: Tamil-complete prototype (`lang=ta`, about 3,300 Tamil characters, storage key `kumari.dashboard.v3`). **Working copy**: newer phone-framed English-first mockup with a partial Tamil dictionary (about 25 terms), storage key `kumari-works-mobile-v1`, a role selector and a `.device` phone frame. | both versions |
| Phone requirement | Not met. `sizePhone()` scales the phone frame to any viewport, and no media query removes the frame on a real phone. | working copy |
| Frontend API use | None. No `fetch` calls, no use of `integration/client.mjs`. All data is embedded fixtures. | both |
| Backend | Go 1.25 service. Single district. One work = one independent item. Bases: running, single, milestone (others marked unsupported). Bill types: part, final. Local bearer tokens, 7-day expiry, created by `kw rotate`. | `backend/internal/service/*` |
| API contract | 94 operations. Route index, embedded routes and OpenAPI must be regenerated together. | `api/runtime.csv`, `routes.json`, `contract.py` |
| Test mode vs pilot | `KW_MODE=test` enables all routes. `pilot` exposes 65 operations and **disables evidence uploads entirely** ("until antivirus integration"). | `documents.go:64`, `gates.md` |
| Tooling here | Docker 29.10 daemon is running. Node 24 present. Python 3.11 present. **Go, psql, initdb are not installed.** Go tests need Go installed or a Docker golang image. | environment |
| Verification run | `python tools/check.py` passes (94 operations, 8 demo works). Nothing else run yet. | |

### Backend defects and gaps found by reading (to confirm by test in Phase 0)

1. **No work-level authorization.** Every identity gets `read`, `download` and `evaluate` (`worker.go` Init grants). `works(false)` (`query.go:42`) returns every work. Permission checks are per operation only, not per block, scheme or assignment. `gates.md` confirms "no per-block isolation". This blocks any real multi-officer deployment.
2. **Evidence and artifacts readable district-wide.** `content()` (`documents.go:16-20`) returns any evidence artifact to any identity with `download`, which is every identity. `artifact()` has the same issue.
3. **Change feed not scoped.** `/mobile/changes` (`query.go:348-362`) returns work IDs and change kinds for the whole district to any `read` identity.
4. **One fractional-paise row blocks the whole import (corrected; fixed).** A row whose covered quantity is fractional and whose value is not whole paise is rejected by `/test/batch` with a 422. The batch still rolls back as a whole, but the error now names the first failing CSV line (for example "Row 5: Amount needs review for precision or range") and does not echo row contents. Covered by `TestRejectedRowIsNamed` and the recovery check. The per-work review state remains a design item for later.
5. **Worker failure is district-wide.** Any failed source fetch in `Step` (`worker.go`, error path) marks the whole register `conflict` and re-evaluates every work, which suppresses eligibility across the district. A transient timeout is treated the same as a bad file.
6. **Local measurements diverge from the source record.** `/measurements/{id}/check` writes into `source_snapshots.row_data` (`documents.go:144`) but not `source_records`. The next import of the same revision will overwrite it. Needs an explicit local overlay model.
7. **Labels are English only.** `labels` is `{"en": ...}` (`source.go:137`, `works()`), and blocks are the same. No Tamil name field exists in the CSV profile or schema.
8. **Pagination is in memory.** `works()` and `register()` load and filter everything per request, and call `calculate` per work. Acceptable for 8 works, not for a district.
9. **CORS allows one exact origin** (`service.go:210`). The Android WebView origin must be added and tested.
10. **Stubs.** `calendars` schedule is a stub. `packages` exist but a work has only one `package_id`. `works` has `physical_state` and `contract_state` only. `retention`, `maintenance` and `advance` evaluators do not exist. Only kw.csv.v1 CSV is accepted.
11. **Stated but unverified:** `/evidence/requests` and several alerts use `q.key` as a policy label. Not a bug yet; flagged for review.

## 1a. Progress log

- **Phase 0 (done):** Go `vet` and `go test -race` pass (golang:1.25 container, go1.25.14, modules verified). `tests/run.py` (the CI journey) passes on a fresh PostgreSQL 16 container: 94 operations, 9 expected failures, worker, upload, JS client and credential rotation. `db/check.sql` was not run.
- **Phase 1 (in progress):** connected read-only view added to `frontend/index.html`: connect sheet with a password-type token field, summary (`/dashboard`), paginated register (`/works`), work detail with eligibility, blockers and source reference. Verified with `tools/ui_smoke.py` against a disposable API: wrong token, correct token, 8 works, KW-001 detail, token not stored, Tamil labels, disconnect, and visible failure when the API is stopped.
- **Phase 2 (in progress):** work-level scope is enforced in the database and API (`backend/db/003_scope.sql`, `internal/service/scope.go`). An assignment sees a work only when its scope has `district=true`, or when the work matches its `blockIds` and/or `schemes`. Missing scope sees nothing. Hidden records answer 404. Covered: every `{workId}`, `{claimId}`, `{taskId}`, `{evidenceId}`, `{measurementId}`, `{artifactId}`, `{settlementId}`, `{alertId}` and `{conflictId}` route; the register, dashboard, claims, tasks, alerts, payments, unmatched suspense, audit, the mobile change feed, artifact content and CSV exports; and body work IDs in claim creation, evidence, measurements, follow-ups and previews. Acting orders take a sanitised scope and inherit the base assignment's scope when none is given. Seeded local identities keep district reach through the migration. Verified with `tests/scope.py` (25 checks, in the CI harness) and the full journey. Contract drift check: no drift.
- **Phase 2 decisions still needed:** (a) defect 5, a transient source fetch failure currently marks the whole register as conflicted and suppresses eligibility district-wide. This is the documented fail-safe in `docs/import.md`, so it is kept. Whether to keep it or to suppress only after 48 h is a policy decision for the department. (b) defect 6, local measurement checks are written over the source snapshot and are overwritten by a new revision. A separate local overlay table is the proposed fix and changes the data model.
- **Phase 2 next:** sign-in (option 2). Planned design: Argon2id password hashing (`golang.org/x/crypto`, a new module dependency), TOTP per RFC 6238 with the standard library, lockout after 5 failed attempts for 15 minutes, a 7-day session token that the server stores hashed, and logout. New operations go through `api/target.yaml` and `scripts/contract.py`, with the contract regenerated together.
- **Defect 4 fixed (handover item 2):** a rejected CSV batch names the first failing row by line number, stores nothing, and does not echo row contents. Changes in `backend/internal/service/source.go` (`atRow`, CSV syntax errors named by line), tests in `service_test.go` (`TestRejectedRowIsNamed`) and `tests/recovery.py`, and a sentence in `backend/docs/import.md`. Verified: `go vet ./...` and `go test -race -count=1 ./...` pass; the full harness (`tests/run.py`, `db/check.sql`) passes on a fresh PostgreSQL 16 container. No contract drift (`scripts/contract.py` regenerated with no diff).
- **Frontend states (handover item 4, partly done):** connected screens show a static read-only header. Session expiry shows "Sign in again" and drops the token. A failed refresh shows the error on the open work. Provisional eligibility is labelled "Provisional value / Not confirmed" and the eligibility label is shown with its raw code. Browser checks (`tools/ui_smoke.py`, Playwright, Chrome) passed at desktop 1280×800 and phone 375×812 (no horizontal overflow); API disconnected shows a visible failure; a degraded register shows KW-001 as provisional, not potential gross; the register was restored afterwards.
- **Not verified yet:** Tamil wording on the new screens was written by the assistant and needs review by a native speaker, including the new English-only state labels and session messages. Load-more paging was only exercised with one page (8 works). Changes are uncommitted on `development`.

## 2. Domain requirements (from the PDFs and scenario file, via subagent summary; verify against originals before coding)

- Works: 20 scenario works, with basis mix single 10, running 3, milestone 3, advance 1, retention 1, service 1, monthly 1. Work kinds: road, house, water.
- Basis rules: completion-only; running account (disjoint verified quantities less prior coverage and live reservations); milestone (named stage certified and package condition met); monthly (period, cutoff, no duplicate periods); advance (authorisation, security validity, cap, recovery schedule); retention (defect period, clearance, withheld amount). First release: only measured-rate rules. The others need their own evaluator and fixtures.
- Multi-item BOQ: uncovered value = verified sanctioned scope minus union of covered and reserved, at each approved revision's rate. Packages can share terms; a change may reassess all members.
- Roles (12 codes): pd, ae, os, aee, qc, prep, review, bdo, vp, acc, data, col. **Gap:** the scenario refers to a "fund controller" with no role code.
- Maker-checker: the same person must not hold both sides of a step.
- Stages: 28 stage keys with a per-work route. Dispatch and acknowledgement record sender, recipient and accountable party. Transfers keep the clock running. Holds need reason, authority, review date and policy version.
- Money: outstanding = approved vendor net minus confirmed credits plus reversals. Tax vouchers and failed transfers count zero. A reversal reopens the debt and never makes quantity billable again.
- Deadlines: reminder at 75%, escalation at +1, +3, +7 days to supervisor, block authority and district queue. Three clocks (wall, working, chargeable). Calendars in Asia/Kolkata. **Missing: per-stage target durations and the approved escalation recipients. These need DRDA input.**

## 3. Blocking decisions for you (I have recommended defaults)

1. **Which frontend is the base?**
   - Recommended: the **working copy** (latest design, uncommitted, must not be lost). Port the Tamil coverage from HEAD into it. Keep HEAD as the reference.
   - Alternative: HEAD as base and port the phone frame.
2. **Phone vs desktop behaviour.** Recommended: keep the phone frame only when the viewport is desktop-width and a pointer is fine (for example `min-width: 700px` and `pointer: fine`). On phones and in the APK, render full-screen with safe-area insets and no frame.
3. **Identity for the real app.** Real sign-in is not implemented. Options: a departmental OIDC provider (needs an owner and a date), or a pilot-only local identity service. Recommended: decide the provider before Phase 5. Phases 1–4 run on test tokens entered in memory.
4. **Where the HTTPS API will run.** Needed for the APK and for CORS. Recommended: a single private HTTPS host, with the Android origin added to `KW_ORIGIN`.
5. **Contract scope for the first release.** Which bases and rule families are required first? Recommended: running and single first, with milestone next. Advance, retention, monthly and service wait for approved rules.
6. **Tamil work names.** Do names need Tamil from the source, or is UI chrome in Tamil enough? Recommended: UI chrome now, source Tamil names as a separate, reviewed contract change.
7. **Committing.** NEXT.md says to leave changes uncommitted. I will do that unless you say otherwise.

## 3a. Decisions recorded (second round)

- **Branches:** `main` is the default and final target. All work happens on `development`, created from `feature/connect-dashboard` at commit `4aa8c11`. One commit per task. Final step: merge `development` into `main`. Nothing is pushed unless asked.
- **Frontend base (decided):** the current file, `frontend/index.html` as committed in `4aa8c11` ("Modified Frontend File", phone-mockup design). Build on this. The original handoff prototype (`671c756`, 276 KB, Tamil) is reference only, for porting its Tamil coverage.
- **Sign-in (decided):** option 2, username and password with an authenticator-app code (TOTP). Backend implications: password hashing, TOTP enrolment, lockout after repeated failures, session expiry and logout, and a login endpoint. Today's backend only issues bearer tokens from the CLI, so this is new work in Phase 2.
- **HTTPS API run:** recommended option adopted. One private HTTPS host, reverse proxy with TLS in front of the Go API, worker and PostgreSQL (Compose). `KW_ORIGIN` set to the Android WebView origin (`https://localhost` for Capacitor by default) plus the web origin. Not deployed yet.
- **Phone frame (decided and implemented):** the framed phone is shown only for desktop browsers with a fine pointer and a window at least 700 px wide. The media rule is `not all and (min-width:700px) and (hover:hover) and (pointer:fine)`. Phones, tablets, the Android WebView and narrow windows get full screen, with safe-area insets, no fake status bar, no bezel and no scaling. Checked with Playwright on five viewports (desktop 1280×800, narrow desktop 600×800, phone 390×844, tablet 768×1024, phone landscape 844×390).
- **Contract types:** the portal's real contract types are not yet known. Principle adopted: each contract type maps to a named evaluator. Unknown or unapproved types are shown as `unsupported` and are never billed. Requires sample TNRD exports (anonymised) before Phase 6.
- **Open question 6 (names):** interface Tamil now, source Tamil names later (recommended option approved).

## 4. Phased plan

Each phase ends with a checkable outcome. Verification rules are in §5.

### Phase 0 · Baseline (no product code changes)
- Install Go 1.25.5 or use a Docker golang image. Run `go vet ./...` and `go test -race ./...` in `backend/`. Record results.
- Run `python tools/check.py`. Record results.
- Start the existing Compose stack with the user's `backend/.env` (do not read it). Confirm 8 works, 1 eligible, 37,500,000 paise. Record evidence without secrets.
- Confirm defects 1, 2, 3 and 4 with a small test each (Go test or HTTP probe with a synthetic identity). A defect is "confirmed" only when a test fails.
- Fix the `Index.html` / `index.html` case mismatch with a deliberate `git mv` once you approve.
- **Exit:** baseline recorded; decisions in §3 answered.

### Phase 1 · Milestone 1: connected read-only path (NEXT.md §1)
Frontend (working-copy base):
- Add a demo/connected switch. Demo keeps the embedded fixtures and is labelled as demo. Connected mode never shows fixtures on failure.
- Test-token input (password field, memory only). No token in `localStorage`.
- Small module `frontend/js/api.js` that wraps `/integration/client.mjs`. Import it through the launcher in dev. Packaging copies it later.
- Fetch `/me`, `/dashboard`, `/works` (paged), `/works/{id}`, `/works/{id}/eligibility`.
- Show source, last refresh, and states: loading, empty, stale, expired session (401), forbidden (403), offline, and API error. Show the request ID on error.
- Disable any local-only mutation while a server record is open.
- Render server strings as text only.

Backend (only if Phase 0 confirms):
- Fix defect 4 so a fractional-paise row becomes a per-work "review" state, not a global 422. Add a Go test and a journey case.

Verification: desktop and 375px widths, Tamil and English, disconnected API shows a visible error, reload keeps values, demo still works.
**Exit:** NEXT.md milestone 1 criteria met. KW-001 shows 800 m checked, 500 m billed, 300 m free and ₹3,75,000 potential. The totals come from the API, not hard-coded.

### Phase 2 · Authorization and safety (backend, before any real data)
- Add assignment scope (block, scheme, date, financial limit) and enforce it in every read and command, including artifacts, aggregates, exports, alerts and the mobile feed. Tests for cross-block denial.
- Fix defects 2 and 3.
- Decide the worker failure policy (defect 5): separate transient fetch errors from bad data.
- Define the local-overlay model for measurements (defect 6), with a migration.
- Contract regeneration: `contract.py`, `runtime.csv`, `routes.json`, OpenAPI together. New migration `003_*.sql`, never edit applied SQL.
- **Exit:** tests show a block-A officer cannot read block-B works, artifacts, changes or exports.

### Phase 3 · Writes and custody (NEXT.md milestone 5)
- Claims: create (reserve), submit, return, revise, cancel, reject, approve. Each with `Idempotency-Key`, quoted `If-Match`, and conflict reload that shows what changed.
- Tasks: dispatch, acknowledge, transfer, hold, resume, inspect, scrutinise, return, notes.
- Evidence: chunked upload with resume by offset, link, review by a different officer. Pilot evidence upload is disabled today, so this needs the antivirus decision.
- Measurements: enter and independent check.
- Tests: wrong role, stale version in two tabs, same write after an uncertain network response, reversal never restores billable quantity.
- **Exit:** full claim journey runs in the UI across distinct synthetic identities.

### Phase 4 · Money, district and alerts
- Settlement, matches and reversals shown from the API. Matching is `acc` only.
- District view: distinct delayed works, overdue claims and overdue tasks shown side by side, never summed.
- Alerts with acknowledge and resolve; visit and intervention planning; export via job polling.
- Show stale and incomplete records clearly.
- **Exit:** NEXT.md milestone 2 (officer inbox, history, alerts, age filters).

### Phase 5 · Reviewed import and status (NEXT.md milestone 3)
- Upload CSV, preview issues, commit by a different user with matching checksum. Show source status, conflicts and resolution.
- Repeat import creates no duplicate.

### Phase 6 · Contract types and ingestion (NEXT.md milestone 4)
- Typed Go model behind the CSV adapter.
- Multi-item BOQ per work and claim (replacing one-item limits).
- Additional evaluators one at a time, each only after its rule is approved by the department: milestone, then advance, retention, monthly, service.
- Package logic (joint billing) with a six-road test.
- Retention and advance ledger rows, outstanding and withheld shown separately.
- Closure statuses split (physical, claim, credit, retention, maintenance).
- **Exit per evaluator:** fixture set agreed with the department, hand-calculated expected values, and tests for each blocker code.

### Phase 7 · Pilot controls (NEXT.md milestone 6; gates.md P1)
- Real sign-in, scoped access, evidence protection and malware scan, approved TNRD or other source, authority matrix, reconciliation, backup and restore rehearsal, monitoring. Largely outside code; needs named owners.

### Phase 8 · Capacitor APK (NEXT.md milestone 7)
- Package the frontend and the client as local assets. Point to the HTTPS API.
- Offline cache per account (`integration/offline.sql` as proposal), durable upload and retry, online recheck before approvals and money.
- Test on a physical Android device: interruption, offline retry, account isolation, logout wipe.
- Phone layout check on device (no frame).

## 5. Verification (every phase)

- `python tools/check.py` from the root.
- Backend: `go vet ./...`, `go test -race ./...`, `python scripts/test-local.py` (needs PostgreSQL tools, or a Docker postgres), `python scripts/contract.py && git diff --exit-code`, OpenAPI validator, `db/check.sql`.
- Web: start `python tools/dev.py web`. Check desktop and 375px phone widths, Tamil and English, error states, reload, keyboard use, disconnected API.
- Each new operation: success, stale version, retried key, wrong role, cross-block case.
- Report at the end of each phase: what changed, what was run, results, what was not verified.

## 6. Known limits that stay true after this plan

- No real TNRD connection. Sign-in is local (password plus authenticator code, 30-day sessions), not the department's identity system. No push delivery, no antivirus scan until Phase 7 decisions are made.
- The register cannot prove completeness from a successful HTTP response.
- Legal rules, escalation thresholds and approval bands are not in any document read. They are scenario values until the department approves them.
- Accounts are local simulations. Nothing sends money or issues a government receipt.

## 7. Immediate next actions (after your answers to §3)

1. Phase 0 baseline and defect confirmation.
2. Phase 1 on the chosen frontend base.
3. Return to you with the Phase 0 report before starting Phase 2, because Phase 2 changes the contract.
