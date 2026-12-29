# Local handover · Kumari Works

Kumari Works tracks works, evidence, measurements, eligibility, claims, approvals, settlements and alerts for the Kanniyakumari district code KKH-35. The local implementation uses synthetic records and test identities. See the [README](../README.md) for startup and [NEXT.md](NEXT.md) for Android, departmental and external ML work.

## Implementation map

| Area | Entry point and behavior |
|---|---|
| Web app | `frontend/index.html`, `app.css` and `app.js` provide the bilingual responsive shell, sign-in, request states and route handling. Business screens live in `works.js`, `workflow.js`, `imports.js` and `district.js`. All business data and writes use the API. |
| API client | `backend/integration/client.mjs` handles requests, change reads and uploads. The local launcher maps it to `/integration/client.mjs`. Session credentials are held in memory. |
| Backend | `backend/cmd/kw` starts the Go API and worker and manages synthetic identities and source sync. `backend/internal/service/` contains the HTTP, identity, workflow, register, district and planning implementations. The API is under `/api/v1`. |
| Database and contract | `backend/db/` contains ordered PostgreSQL migrations. `backend/scripts/contract.py` generates `api/openapi.yaml`, `api/runtime.csv` and `internal/service/routes.json` in the backend module. |
| Future offline design | `backend/integration/offline.sql` sketches the Android cache and pending intents. The browser currently requires the API. |

## Data and workflow boundaries

- The backend authorizes operations and scopes work, related records, exports and mobile changes. Seeded officers model local roles, including district and restricted scopes. Username, password and authenticator-code sign-in uses enrolled identities. Disposable developer tokens are also available for synthetic testing.
- The register imports a complete snapshot through one mapping. It accepts CSV, flat JSON, XML and a literal single-sheet XLSX file, plus a configured read-only PostgreSQL snapshot. Publication requires a separate reviewer. Invalid imports retain actionable issues. The [import guide](../backend/docs/import.md) describes freshness, revisions and conflict handling.
- Local verification overlays remain separate from upstream source facts. An eligibility decision uses verified quantity, previously covered quantity, live reservations and applicable agreement rules. Stale, incomplete and unsupported cases suppress new billing decisions.
- Claim custody records dispatch, receipt, inspection, return, correction and approval against server-side versions and permissions. Settlement, suspense, credits and reversals are local accounting records. Reversals reopen balances without making the same quantity billable again.
- Visit and intervention previews, alerts, calendars and additional duties use local, deterministic inputs. Departmental rules, calendars, infrastructure and source permissions require independent validation before a pilot.

## Verification entry points

| Check | What it covers |
|---|---|
| `python tools/check.py` | Layout, development tasks, API inventory and example register |
| `go vet ./...` and `go test -race ./...` in `backend/` | Static and unit checks |
| `python backend/scripts/test-local.py` | Disposable HTTP/worker journey, authorization, authentication, source recovery and SQL checks. Node enables adapter checks. |
| `python backend/scripts/test-local.py --ui` with `KW_BROWSER` | Browser sign-in, English and Tamil rendering, and multi-officer workflow and import journeys. See the individual checks in `tools/ui_smoke.py`, `tools/workflow_browser.py` and `tools/import_browser.py`. |
| `backend/tests/browser.py` with `KW_BROWSER` set through the backend harness | Browser coverage of the shared JavaScript adapter |

The earlier handover at Git commit `5cc1fcf` records the read-only integration stage. Its prototype behavior, branch instructions and test totals describe that historical snapshot.
