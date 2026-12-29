# Verification record · backend 0.2

Tested on Linux with Go 1.25.5, PostgreSQL 16.2, Python 3.12.16 and Node 24.24.0. The verification used an isolated database, synthetic credentials and the eight-row sample register. The browser check used local Chromium and a test webpage that loaded integration/client.mjs. No real authority, data or payment service was involved.

| Check | Observed result |
|---|---|
| go mod verify, go vet ./..., go test -race ./... | Passed. Unit coverage includes quantities, precision, invalid CSV, revision equality, working calendar and pilot route restrictions |
| python scripts/test-local.py | Passed. A temporary database ran real migrations, a built Go server and the HTTP journey |
| API coverage | All 94 method/path pairs received their expected success status at least once in test mode. Nine expected HTTP failures were observed. Counts refer to exercised routes, not complete branch coverage |
| Request concurrency | Two competing 200 m drafts against the same 300 m free balance yielded one success and one conflict. Cancelling the winner restored ₹3,75,000 |
| Retry and version control | Replaying the same request returned the stored result. A changed payload with the same key conflicted. An obsolete claim version failed |
| Evidence | Full upload and chunked upload, duplicate offset rejection, document and measurement review. The district reviewer could read an import and rule document. An unrelated engineer could not fetch the private import |
| Claim path | Hold, resume, dispatch, receipt, transfer, submission, inspection, rejection, return, corrected revision, scrutiny and approval |
| Payment | ₹2,00,000 and ₹50,000 matched, then a ₹50,000 reversal reopened exactly ₹50,000. Remaining unbilled value stayed ₹1,25,000 |
| Time and worker | A 7-day advance plus an exact replay yielded tiers 1–4. A further 3 days produced tier 5 once. The check uses the test clock and scheduler logic |
| Source failure | A fresh ₹3,75,000 case became unavailable on a malformed snapshot. A valid HTTP replay restored it. Another replay preserved a single eligible work. Existing works were not deleted |
| Rules and supervision | Published and retired a test trigger, resolved a corrected conflict, recorded and revoked an acting order, generated a visit plan, compared interventions and resolved a follow-up |
| Database guard checks | db/check.sql passed and rolled back. Verified over-allocation, release, duplicate matching, wrong payee, over-reversal and preserved coverage |
| Client | Node checked reads, uploads, mobile cursor iteration and rejection of another origin. Chromium checked cross-origin GET, POST and the ₹3,75,000 decision |
| API desk | Opened locally in Chromium. Search identified one approval route. Pilot filter left 65 operations. All cards expanded without horizontal overflow at 375 CSS pixels |
| Extra tools | Local mock HTTP response matched the fixture. The XLSX helper produced the same eight CSV rows |
| Contract | The OpenAPI 3.1 document passed openapi-spec-validator 0.9.0. Current route counts are 42 GET, 51 POST and 1 PUT |

## How to reproduce

Run the test instructions in README.md. For the optional browser call install the Playwright Python package, set KW_BROWSER to an installed Chromium executable and leave loopback ports 18085 and 18086 free. When no KW_BROWSER is supplied the browser step is skipped. When Node is absent the JavaScript checks are skipped.

The process-level test exercises one-off sync runs, scheduled logic through the isolated clock and API calls. It does not establish continuous multi-day reliability or recovery after arbitrary crashes. The Go race detector covered the Go unit tests. The independent HTTP suite used a normal build.

## Outstanding validation

- First run in Docker Compose, Windows, a remote deployment and the hosted CI platform. The YAML files were parsed locally.
- Full migration of the earlier HTML dashboard, actual Capacitor builds, hardware testing, offline durability and notification delivery.
- Government interface access, real register completeness, approved billing rules, actual officer authority and independently reconciled accounts.
- Load, failover, full restore, cross-jurisdiction authorization, external assessment of file handling and data protection, and measurable pilot impact.

Use docs/gates.md for the acceptance checklist. Avoid claiming production readiness or a measured reduction in delays from these tests.
