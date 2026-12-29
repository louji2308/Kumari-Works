# Kumari Works backend
*01   /   KKH-35     •     IMPLEMENTATION HANDBOOK     /     VERSION 0.2*

**Start with the Keeriparai pipeline.** An engineer has verified 800 m. Earlier bills cover 500 m. At ₹1,250 per metre, 300 m represents a potential claim of ₹3,75,000. Can the district see that amount before a bill number exists?

The included Go service calculates it from the imported register, assigns a preparation task and reduces the amount as drafts reserve scope. It also shows when source gaps make that conclusion unsafe.

> The package runs locally on synthetic records. No official TNRD data, government logins, payment instructions or messages are involved. The current frontend and APK still need to be connected.

## Choose a starting point

| Goal | Read and run |
|---|---|
| Start the server | Pages 2–3 and README.md. Check the eight sample works |
| Integrate a screen | Pages 4 and 10. Open the offline API desk in docs |
| Bring a new dataset | Page 5, docs/import.md and examples/works.csv |
| Implement eligibility or billing | Pages 6–8. Follow the journey test across roles |
| Build the district review | Page 9. Compare late works, claims and individual tasks |
| Verify or extend the system | Pages 11–12, docs/gates.md and docs/verification.md |

## Which specification should the team follow?

Use **api/openapi.yaml** for the running HTTP contract, **api/runtime.csv** for operation permissions and **examples/http.json** for captured examples. The offline API desk brings all three together. The server and tests use the same operation definitions.

The earlier architecture and plan are included for design context. Of 91 earlier operation designs, 88 have executable counterparts. Six additions cover mobile refresh, device enrolment and revocation, chunk uploads, authenticated content retrieval and a synthetic batch. Formal clearance and closure remain deferred. A destructive reset endpoint is deliberately absent.

---
# Start the service
*02   /   LOCAL SETUP     •     WINDOWS POWERSHELL*

Use Docker Desktop with Linux containers, Compose v2 and Python 3.11 or later. Open PowerShell inside the extracted folder that contains compose.yaml. The first build needs network access for images and dependencies.

## 1   Create a private local configuration

```powershell
python scripts/setup.py
docker compose up -d --build
docker compose ps -a
Invoke-RestMethod 'http://127.0.0.1:8080/healthz'
```

Expect the database to become healthy and initialize to exit successfully. The API and worker stay running. The health response should say **ok**. If startup fails, inspect the services with `docker compose logs initialize api worker`.

## 2   Sign in locally and read the district total

```powershell
$token = (docker compose exec -T api kw rotate pd).Trim()
$h = @{ Authorization = "Bearer $token" }
$api = 'http://127.0.0.1:8080/api/v1'
Invoke-RestMethod "$api/me" -Headers $h
Invoke-RestMethod "$api/dashboard" -Headers $h
```

| Fresh installation | Expected result |
|---|---|
| works | 8 synthetic projects |
| eligibleUnbilled | 1 work with uncovered, eligible quantity |
| unbilledPaise | 37,500,000 paise or ₹3,75,000 |
| Local identity | pd in test mode |

## 3   See the reasons and stop safely

With Node 20 or newer, run `$token | node scripts/snapshot.mjs` for a table of every work, decision, value and next action. The README also includes a PowerShell-only lookup for KW-001.

Stop with `docker compose down`. The named volume persists. Protect the generated .env file and keep it with the same database. Rotation invalidates the previous credential for that identity.

> The native Go and PostgreSQL path was tested. Docker was unavailable in the build environment. The Compose path needs a first-run check on your machine.

---
# How the pieces fit together
*03   /   ONE SERVICE     •     TWO RUNNING PROCESSES     /     ONE DATABASE*

The web application and Android client share the same HTTPS API in the intended deployment. The API process handles requests. A separate worker refreshes sources and checks deadlines even when every client is closed. Both use the same Go package and database.

## Trace one change

| Component | Responsibility and implementation |
|---|---|
| Router and identity | service.go authenticates, authorizes, validates JSON and opens a transaction |
| Register | source.go validates a snapshot, retains its revision, calculates the decision and updates the work task |
| Custody | workflow.go handles reservations, stages, handoffs, returns, approval and settlement |
| Documents | documents.go stores local bytes, links evidence, records measurements and writes CSV exports |
| Rules and calendar | registry.go reviews rule versions and conflicts. calendar.go computes deadlines in Indian local time |
| Time and data | worker.go refreshes sources, rechecks stale work and creates internal alerts |
| Read side | query.go assembles registers, filtered counts, histories, jobs and mobile change pages |
| Planning | planning.go compares hypothetical outcomes and schedules a single officer’s visits |

All filenames above are under **internal/service/**. The CLI starts in **cmd/kw/main.go**. Build once with `go build -o kw ./cmd/kw`. The same executable supports init, rotate, sync, api and worker.

## Keep responsibilities separate

The application owns local tasks, simulated claims, comments, evaluations and their history. A future authorized source must own official work status, contract versions, register completeness and accounting events. Every imported field needs an identified owner.

The 40 application tables include structures reserved for future features. Read db/001_core.sql and db/002_runtime.sql together. A table for an outbox, package or dependency does not establish that a delivery worker, package evaluator or dependency graph is active.

---
# HTTP rules for every client
*04   /   API CONTRACT     •     BASE PATH /api/v1*

**Discover first.** Fetch /me and /catalog. The local profile uses an Authorization bearer token. Keep it in memory during the demo. It expires in seven days of real time. The simulated task clock has no effect on token expiry.

| Identity | Main test responsibility |
|---|---|
| data, pd | Import and draft rules, then independently publish and supervise |
| ae, os, aee | Record measurements, then check or inspect independently |
| prep, alternate | Prepare claims and exercise same-role custody transfer |
| qc, review, bdo | Review quality, scrutinise a claim and decide approval |
| acc | Reconcile matched credits and reversals |
| vp, col | Read, refer or supervise within their assigned permissions |

## Write a command safely

1. Read the latest decision, task or claim. The path uses its UUID. A display code such as KW-001 is a search term.
2. For each logical command create a UUID **Idempotency-Key**. Persist the exact body together with the operation and version before retrying an uncertain result.
3. Where the CSV marks if_match as True, send the target resource version in a quoted header such as `If-Match: "3"`. Claim and task versions are independent.
4. Send JSON for POST or application/octet-stream for the full content PUT. After success refetch related records. Follow resourceIds and /jobs/{jobId} for deferred work.

| Response | Client action |
|---|---|
| 401 or 403 | Reauthenticate or explain that the assignment lacks permission |
| 409 or 412 | Refetch, compare changed facts and seek a fresh decision. Reuse the key only for an identical retry |
| 413, 415, 422 or 428 | Correct size, media type, inputs or the missing version |
| Timeout or 5xx | Retain the original key, check outcome, back off and retry within limits. Record requestId for investigation |

Lists generally return items, total and nextCursor. Send the returned cursor unchanged. The default page is 25 with a maximum of 100. The mobile change feed uses its own numeric cursor.

---
# Import a new work
*05   /   TNRD ADAPTER BOUNDARY     •     PROFILE kw.csv.v1*

Scheduled snapshots and reviewed uploads use the same register mapping. See [the import profiles](import.md#input-profiles) for CSV, JSON, XML and Excel. For a real TNRD interface, map the authorized response once the department supplies the format, cut-off and data ownership rules.

## Select one input path

| Path | Operation |
|---|---|
| Native test file | Set KW_SOURCE_FILE to examples/works.csv and run kw sync. Make changes on a copy |
| Loopback mock | Start python scripts/mock-source.py on the API host. Set KW_SOURCE_URL to http://127.0.0.1:8090/snapshot.csv in the native worker |
| Reviewed upload | `data` uploads the file and requests a preview. A separate `pd` identity checks the preview, original file and checksum before publishing |
| Trusted test workbook | Upload `examples/works.xlsx` directly through the reviewed upload path |

## A five-minute acceptance exercise

Clone the KW-001 row as KW-NEW with distinct agreement and book references. Set measuredQty to 850 and coveredQty to 500. Leave the unit rate at 125000 paise and reservedQty at zero. The new claim should add **₹4,37,500** to the initial total, making **₹8,12,500**.

Re-submit identical bytes. No second work should appear. Then raise revision to 2, set registerComplete to false and refresh. The added value should disappear and a source-check task should replace preparation.

## What freshness means

The single source carries a per-work asOf watermark. TEST_NOW uses the isolated test clock. A changed payload requires a higher per-work revision. Replaying an unchanged old row never makes it fresh. Rows omitted from a batch remain in the register.

> A signing officer must establish completeness across measurements, prior bills and reservations. A successful HTTP response alone cannot establish it. The sample uses one declared flag and a 48-hour window. Both need departmental validation.

See docs/import.md for every column, permitted value, precision rule and correction procedure.

---
# Invisible Bill Detection
*06   /   DECISION LOGIC     •     SOURCE, CONTRACT, QUANTITY AND PROOF*

For each work, fetch the current snapshot, its agreement line and the latest applicable rule. The sample supports cumulative running quantities, final-only work and a simplified milestone gate. It uses an imported trigger if no reviewed override applies.

## Why an item may be blocked

| Condition | Decision and next action |
|---|---|
| Failed feed, missing register or old watermark | uncertain. Refresh before making an unbilled claim |
| Other billing basis | unsupported. Obtain an approved evaluator |
| Quantity exceeds scope or approval is absent | revision_required. Check sanction and variation |
| Conflicting coverage or rejected QC | disputed. Correct the source and resolve the conflict |
| Milestone unmet or single work below 100% | not_due. Wait for the agreed trigger |
| No measurement or independent check | measurement_pending or verification_pending |
| Missing QC | evidence_missing. Request and review the report |
| All quantity already committed | reserved or covered. Follow the existing obligation |
| Checks complete and a positive balance remains | eligible_unbilled. Show reason, quantity, value and owner |

The first blocker determines the primary state. Display the entire blockers array so other prerequisites remain visible. The line carries verifiedQty, coveredQty, reservedQty, freeQty and the unit rate. Blocked work contributes zero to the unbilled total.

## Recalculate rather than store a label

Free quantity equals checked cumulative quantity less billed and reserved scope. At 800 m verified, 500 m billed and 100 m reserved, 200 m remains. At ₹1,250 per metre that is **₹2,50,000 gross**. Quantities use exact decimals, money uses integer paise and fractional paise require review.

This formula assumes disjoint coverage on one independent item. Multi-road packages, multiple rates, chainage overlaps, staged final bills, retentions and amendments need explicit line-level modelling. A source that already includes a local claim must be reconciled before combining totals.

---
# A claim from draft to approval
*07   /   CUSTODY     •     CORRECTIONS     /     EVIDENCE*

Begin with GET /works/{workId}/eligibility. Use the current decision ID and the selected lot ID. In the test profile prep can reserve 200 m of the 300 m currently available.

```json
{
  "decisionIds": ["<current-decision-uuid>"],
  "billType": "part",
  "lines": [{"lotId": "<lot-uuid>", "qty": "200"}],
  "payeeRef": "DEMO-1",
  "evidenceIds": []
}
```

Send this shape to POST /claims after replacing both IDs. A new draft reserves the scope. The outstanding unbilled estimate becomes ₹1,25,000. Competing drafts must use a fresh decision. Cancelling an eligible draft releases the reservation.

## Test the exception path as well as success

| Officer | Action and control |
|---|---|
| prep | Submit an open draft. A hold records its reason and review date. Resume keeps the original stage age |
| alternate | Acknowledge a same-role dispatch. Sender remains owner in transit. An authorized transfer changes ownership directly |
| aee | Record inspection. Acceptance opens scrutiny. Failure returns the claim |
| review | Return combined defects against a revision or accept scrutiny |
| prep | Correct and resubmit. Changing scope or payee requires cancellation and a new draft in this release |
| bdo | Approve or reject the current revision. Approval converts held scope to covered and starts the accounts task |

## How evidence travels

Reserve an artifact with size, digest, purpose and work ID. Upload the full content or resume by byte offset. Link it using /evidence, then have a different officer review it. The local upload limit is 8 MiB. Size, digest and file-signature checks provide limited assurance. No antivirus scan runs.

For a cumulative measurement use fromQty "0" and the accepted new total as toQty. Independent checking can update the local snapshot. Imported measurements remain distinguishable from local entries through the source and event history.

---
# Keep billing and payment separate
*08   /   FINANCIAL RECONCILIATION     •     SYNTHETIC EVENTS ONLY*

A claim answers how much work has been billed. A settlement answers how much the payee has actually received. A credit reversal affects the second answer. Returning those metres to the unbilled queue could cause a second bill for work already approved.

## Follow the numbers in tests/journey.py

| Event on the 200 m claim | Outstanding to payee | Still unbilled on the work |
|---|---|---|
| Approval at ₹1,250/m | ₹2,50,000 | 100 m or ₹1,25,000 |
| Match a ₹2,00,000 credit | ₹50,000 | 100 m or ₹1,25,000 |
| Match a second ₹50,000 credit | ₹0 | 100 m or ₹1,25,000 |
| Reverse that second credit | ₹50,000 | 100 m or ₹1,25,000 |

## Read and verify a settlement

1. Fetch /claims/{claimId}/settlement for the net amount and version. The demonstration sets net equal to gross.
2. With the data identity inject a synthetic /test/events record. For a reversal link the original credit. Use a unique reference for each external event.
3. With acc match the event through /payments/{settlementId}/matches. Provide the current settlement version, amount, reason and an accepted evidence ID.
4. Read the settlement, /transactions and /receipt under the claim. The receipt carries official=false. Investigate /payments/unmatched separately.
5. Verify that settled closes the credit task and reopened creates an accounts follow-up. The work’s approved coverage must survive both.

## Before live accounts data

Establish the authoritative ledger and link claim revisions to approved payee references. Model taxes, recoveries, retention, advances and split payments. Validate duplicates, partial allocations, ambiguous payees and reversals against independently reconciled statements. Keep physical completion, financial settlement, retention release and maintenance closure separate.

> This release can demonstrate local matching and reversal. It never sends money or issues a government receipt.

---
# Monitor every stage of delay
*09   /   DISTRICT REVIEW     •     ALERTS AND WHAT-IF PLANNING*

A district officer needs the number of distinct late works even when no claim exists. Keep **delayedWorks**, **overdueClaims** and **overdueTasks** side by side. They count overlapping sets. Adding them creates double counting.

| Task lifecycle | Drill-down and examples |
|---|---|
| pre_bill | GET /tasks?lifecycle=pre_bill for measurement, check, quality, sanction, source refresh and preparation |
| in_bill | Filter lifecycle=in_bill for reserved drafts, inspection, returns, scrutiny and approval |
| post_approval | Filter lifecycle=post_approval for credit, partial settlement and reversal |

## What runs when the app is closed

The worker checks tasks roughly every ten seconds and polls a configured source every five minutes. The local fallback target is 72 elapsed hours. A matching reviewed calendar may set a working-minute deadline. The 75% reminder uses elapsed time between entry and due date. Holds retain the original deadline.

| Threshold | Demonstration recipient |
|---|---|
| 75% elapsed and deadline reached | Current assignment receives two distinct reminders |
| One day late | aee receives a supervisory alert |
| Three days late | bdo receives a block review |
| Seven days late | pd receives a district review |

Use /test/clock with days 1, 3 or 7. A seven-day advance from task entry is different from seven days overdue. For a 72-hour target, advance seven and then three days. The integration test checks all five tiers and retries the first request without duplicating it.

## What-if and visits

The intervention preview compares selected tasks that will be late by a horizon with a scenario in which selected blockers clear. It deduplicates work IDs. The visit preview sorts by deadline with one officer, 15 minutes of assumed travel per leg and 30 minutes per visit. Publishing a feasible plan records scheduling only.

Treat both tools as explainable planning aids. They have no trained prediction model, road routing or independently measured savings. In-app alert creation gives no proof of external message delivery.

---
# Connect the dashboard and APK
*10   /   JAVASCRIPT CLIENT     •     ONE SERVER FOR WEB AND ANDROID*

Keep the Go service and PostgreSQL on a server. Package the mobile interface and client separately. Use a reachable HTTPS origin for devices. A phone’s localhost points to the phone itself. Keep the demo server private.

## Replace the first three frontend reads

```javascript
import { kumari } from './integration/client.mjs'
const kw = kumari(apiOrigin, async () => session.accessToken)
const me = await kw.request('me')
const dashboard = await kw.request('dashboard')
const page = await kw.request('works?limit=25')
```

Provide apiOrigin without /api/v1. Inject a session provider for the active account. The local server accepts a single exact KW_ORIGIN. Match the browser or actual WebView origin, including scheme and port.

| Current frontend responsibility | Replace it with |
|---|---|
| Role selector and embedded work array | /me, /catalog and paged /works results |
| Local progress thresholds | /works/{workId}/eligibility and its reasons |
| Advance a workflow index | Explicit command, version check and a fresh timeline |
| Payment reference text | /settlement and /transactions under the relevant claim |
| Simulated timer | Worker-generated /alerts and server due dates |

## Offline work to implement in the app

Use integration/offline.sql as a local schema proposal. Maintain a separate encrypted cache per account. The client’s changes method retrieves ordered work invalidations. Commit each page and cursor atomically. Re-fetch affected records, the dashboard and alerts. A cursor alone is insufficient for full reconciliation.

Persist a request UUID and immutable body per offline draft. Use a durable Android worker for retry. Resume uploads using receivedBytes and a stable key per offset. Require an online recheck before approvals, financial matches and authority changes. Wipe account data on logout.

The adapter and upload flow have been exercised with Node. Capacitor packaging, secure sign-in, encrypted local persistence, real push delivery and physical device tests remain open. See [Android offline-first design](https://developer.android.com/topic/architecture/data-layer/offline-first) and [OAuth for native apps](https://www.rfc-editor.org/rfc/rfc8252).

---
# Test, extend and recover
*11   /   ENGINEERING RUNBOOK     •     DEVELOPMENT AND OPERATIONS*

## Run against a disposable database

Install Go 1.25.5, PostgreSQL 16 tools, Python 3.11+ and Node 20+. Run as a regular user. Ensure initdb, pg_ctl and psql are on PATH. Keep TCP port 18085 free. Run from the repository root.

```sh
go vet ./...
go test -race ./...
python scripts/test-local.py
python -m pip install -r scripts/requirements.txt
python scripts/contract.py
python -m openapi_spec_validator api/openapi.yaml
python scripts/reference.py
```

The harness creates a temporary PostgreSQL cluster and exercises the actual HTTP server. It checks the JavaScript client when Node is present, then runs the database checks in a rollback-only transaction. Never run the journey against a shared dataset.

## Add a new operation

1. Define permission, mode, body, expected conflict and response. Edit the base contract or the runtime changes in scripts/contract.py. Regenerate the route index, runtime OpenAPI and embedded routes together.
2. Add a fresh numbered migration for schema changes. Preserve previously applied SQL files. Rebuild the executable and run kw init.
3. Implement the handler, authorization, state transition, audit and mobile invalidation. Validate both request and response. Retain a way to reconstruct the decision later.
4. Extend tests/journey.py with success, stale version, retry and wrong-role cases. Refresh the synthetic example set and HTML. Run the verification commands before review.

## Triage failures

| Symptom | Investigate first |
|---|---|
| Connection or startup failure | Database URL, mode, migration state, port and initializer logs |
| Unexpected zero eligibility | Source health, per-row watermark, current revision, QC, approved cap and reservations |
| Late alerts absent | Worker process, task state, due date, current recipient and mode |
| Response 409 after a mobile retry | Compare key, exact body, version and current decision before issuing a different intent |

The local write path serializes commands with a [PostgreSQL advisory lock](https://www.postgresql.org/docs/current/explicit-locking.html). Plan narrower locks and indexed pagination only after reproducing the concurrency tests at scale.

---
# From prototype to deployment
*12   /   RELEASE DECISIONS     •     KKH-35 REQUIREMENT MAP*

This map follows the eight expectations recorded in the project’s earlier KKH-35 problem statement review. The final column identifies what the demonstration still needs to prove for departmental use.

| Expectation | Working locally | Acceptance evidence still required |
|---|---|---|
| R1 · Retrieve works | File, test HTTP pull and reviewed import | Authorized source, completeness, daily reconciliation and outage handling |
| R2 · Prescribed routes | Scheme, value and basis rule lookup with a fixed workflow | Signed route matrix, officer limits and policy changes across active bills |
| R3 · Find due bills | Explainable free quantity and blockers | Verified multi-item, package and actual agreement cases |
| R4 · Track stages | Draft through credit with correction loop | Official stage mirror and authority for each change |
| R5 · Custody and time | Assignment, transit, hold and age | Real jurisdiction, delegations, leave, pauses and approved calendar |
| R6 · Automatic reminders | Five internal escalation thresholds | Approved ladder, actual delivery and repeated-delay accountability |
| R7 · District visibility | Filtered queues, amounts and distinct counts | Reconcile results to scoped source totals and test performance |
| R8 · History | Actor, time, decision inputs and local event history | Independent retention, authorized access and historical reconstruction |

## Recommended order of work

**P0 — Demonstrate.** Connect the current HTML to live local reads. Show an unseen CSV, a changed measurement, a competing draft, a stale feed and a reversal. Use synthetic records throughout.

**P1 — Establish a monitoring pilot.** Secure source access, real identity and scoped reads. Reconcile against a reviewed reference sample. Protect evidence and exercise restore procedures. Run alongside the existing process.

**P2 — Enable operations selectively.** Add official rules, multi-item coverage, authenticated custody, accounts integration and approved delivery channels. Release individual commands only after their owners approve the controls.

> The next milestone is an officer opening the dashboard and independently tracing a new unbilled amount back to the agreement, measurement, prior coverage and responsible assignment. See docs/gates.md for the full checklist.
