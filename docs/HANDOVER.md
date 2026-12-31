# Local handover · Kumari Works

Kumari Works tracks works, evidence, measurements, eligibility, claims, approvals, settlements and alerts for the Kanniyakumari district code KKH-35. The local implementation uses synthetic records and test identities. See the [README](../README.md) for startup, [AUTHENTICATION.md](AUTHENTICATION.md) for pilot account setup and phone testing, and [NEXT.md](NEXT.md) for Android, departmental and external ML work.

## Implementation map

| Area | Entry point and behavior |
|---|---|
| Web app | `frontend/index.html`, `app.css` and `app.js` provide the bilingual responsive shell, sign-in, request states and route handling. Officer enrollment and administration live in `identity.js`. Business screens live in `works.js`, `workflow.js`, `imports.js` and `district.js`. All business data and writes use the API. |
| API client | `backend/integration/client.mjs` handles requests, change reads and uploads. The local launcher maps it to `/integration/client.mjs`. Session credentials are held in memory. |
| Backend | `backend/cmd/kw` starts the Go API and worker and manages synthetic identities, administrator bootstrap and source sync. `backend/internal/service/` contains the HTTP, identity, workflow, register, district and planning implementations. The API is under `/api/v1`. |
| Database and contract | `backend/db/` contains ordered PostgreSQL migrations. `backend/scripts/contract.py` generates `api/openapi.yaml`, `api/runtime.csv` and `internal/service/routes.json` in the backend module. |
| Future offline design | `backend/integration/offline.sql` sketches the Android cache and pending intents. The browser currently requires the API. |

## Data and workflow boundaries

- The backend authorizes operations and scopes work, related records, exports and mobile changes. Seeded officers model local roles, including district and restricted scopes. Username, password and authenticator-code sign-in uses enrolled identities, administrator-issued invitations, recovery, suspension/restoration and session revocation (8-hour absolute, 20-minute idle). Disposable developer tokens remain available in `KW_MODE=test`.
- Data integration. Administrators use the desktop administration page (`admin.html`, section **Data integration**). Data operators draft input profiles and upload files. A different officer publishes. The officer phone app shows the published register. Officer upload screens remain for the standard register.
- Automatic connectors (`db/012_connectors.sql`, `backend/docs/import.md`). Administrators schedule HTTPS feeds, watched-folder files and a read-only database view. Each run uses the same validation and conflict rules as an upload, and nothing is retired when a later snapshot omits a work. The pilot now mounts the officer write routes; `/test/*` stays test-only. Browser journeys for the enabled screens have not been run in this change.
- The register imports a complete snapshot through one mapping. It accepts CSV, flat JSON, XML and a literal single-sheet XLSX file, plus a configured read-only PostgreSQL snapshot. Input profiles (`db/011_import_mappings.sql`) map a provider's headers, units, labels and timestamps before the canonical rules apply. Publication requires a separate reviewer. Invalid imports retain actionable issues. Direct and automated imports reject the batch atomically, name the first failing row without echoing row contents, and store nothing. The [import guide](../backend/docs/import.md) describes freshness, revisions and conflict handling.
- Local verification overlays remain separate from upstream source facts. An eligibility decision uses verified quantity, previously covered quantity, live reservations and applicable agreement rules. Stale, incomplete and unsupported cases suppress new billing decisions.
- Claim custody records dispatch, receipt, inspection, return, correction and approval against server-side versions and permissions. Settlement, suspense, credits and reversals are local accounting records. Reversals reopen balances without making the same quantity billable again.
- Visit and intervention previews, alerts, calendars and additional duties use local, deterministic inputs. Departmental rules, calendars, infrastructure and source permissions require independent validation before a pilot.

## Verification entry points

| Check | What it covers |
|---|---|
| `python tools/check.py` | Layout, development tasks, static web and authentication assets, API inventory and example register |
| `go vet ./...` and `go test -race ./...` in `backend/` | Static and unit checks |
| `python backend/scripts/test-local.py` | Disposable HTTP/worker journey, authorization, authentication, identity lifecycle, source recovery and SQL checks. Node enables adapter checks. |
| `python backend/scripts/test-local.py --ui` with `KW_BROWSER` | Browser sign-in, English and Tamil rendering, and multi-officer workflow and import journeys. See the individual checks in `tools/ui_smoke.py`, `tools/workflow_browser.py` and `tools/import_browser.py`. |
| `python backend/scripts/test-local.py --pilot` with `KW_BROWSER` and OpenSSL | Disposable HTTPS pilot browser journey for bootstrap admin, invitations, enrollment, recovery, suspension and sign-in |
| `backend/tests/browser.py` with `KW_BROWSER` set through the backend harness | Browser coverage of the shared JavaScript adapter |

## Local continuity notes

- Local planning notes remain preserved in [PHASE-8-PLAN.md](PHASE-8-PLAN.md) (Android/Capacitor readiness) and [PHASES-3-8-PLAN.md](PHASES-3-8-PLAN.md) (historical planning reference; Phases 3–5 are implemented in the modular web app).
- `tools/ui_import.py` and `tools/ui_journey.py` are legacy scripts targeting the pre-modular monolithic `frontend/index.html` DOM. For the current UI, use `tools/ui_smoke.py`, `tools/workflow_browser.py` and `tools/import_browser.py` through `python backend/scripts/test-local.py --ui`.
- Keep commits free of `Co-Authored-By` trailers when requested by repository contributors, and keep all credentials, tokens, invitations, setup keys and `.env` contents out of code, commits, logs and screenshots.
- The earlier handover at Git commit `5cc1fcf` records the read-only integration stage. Its prototype behavior, branch instructions and test totals describe that historical snapshot.
