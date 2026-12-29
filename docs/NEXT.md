# Codex work queue

## First task to paste into Codex

> Read AGENTS.md and README.md. Implement milestone 1 below using the existing frontend and backend. Preserve the dashboard design, Tamil and English, and the original demo mode. Check the running API contract before editing. Complete the implementation and verification, then summarize the diff, tests and gaps. Leave the changes uncommitted for review.

## 1. Connect a small read-only path

Use the existing dashboard design. Start by locating dash(), register(), render(), transition() and confirmAction() in frontend/index.html. Avoid large formatting diffs. Introduce small web modules as needed.

1. Keep a clearly labelled demo option. Add a connected option with a temporary local test session. Accept the test token through a password input and hold it in memory only. A real login flow is a separate step.
2. Use /integration/client.mjs from the development server with the API origin http://127.0.0.1:8080. The adapter adds /api/v1. Fetch me, dashboard, works and works/{workId}/eligibility. Start with the summary, a paginated register and the source-backed eligibility details for the selected work.
3. Keep API IDs, labels and units separate. The browser demo and the API have different synthetic datasets. Never join rows by array position or work name. Render external text safely. Do not inject server strings as HTML.
4. Label the source and last refresh. Handle loading, empty, stale, expired session, missing permission and offline states. Disable any mutation that still depends on localStorage while viewing connected results. Do not fall back to fixture totals.
5. Validate desktop and phone widths. Prove that reloading the work from the API preserves its values. Test the disconnected API case. Verify demo mode still works in Tamil and English.

On a fresh test database the API reports 8 works, 1 eligible unbilled case and 37,500,000 paise. KW-001 should show 800 m checked, 500 m billed, 300 m free and ₹3,75,000 potential gross. Do not hard-code these totals. They can change as the test database ages or receives new data.

## 2. Work queue after the first review

| Order | Goal | Completion check |
|---|---|---|
| 2 | Officer inbox, task history, alerts and age filters | A delayed work without a claim appears in the district view. An officer can trace custody |
| 3 | Reviewed CSV import and status | A different user reviews the uploaded file and publishes the checksum. A repeat import creates no duplicate |
| 4 | Contract and ingestion improvements | Use a typed Go model behind the existing CSV adapter. Add independently versioned work, agreement, measurement and coverage updates. Missing data stays unknown. Avoid adding speculative connectors |
| 5 | Authenticated commands and evidence | Test failed inspection, return, correction, resubmission, approval, partial payment and reversal across distinct synthetic identities |
| 6 | Pilot controls | Establish real sign-in, scoped access, file protection, approved TNRD source, authority matrix and reconciliation. Use backend/docs/gates.md |
| 7 | Capacitor APK | Package the frontend and client together. Point to a reachable HTTPS API. Test interruption, offline retries and account isolation on an Android device |

Each row can be split into multiple changes. Update this queue as decisions are made. The Go backend and PostgreSQL stay on the server.

## Review request

> Review my current diff for incorrect financial units, mismatched IDs, unauthorized actions, duplicate mutations, stale data, Tamil regressions and test gaps. Give findings in priority order with file locations and a reproduction case. Do not edit files during this review.
