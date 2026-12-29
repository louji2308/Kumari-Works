# Kumari Works · instructions for Codex

This repository contains the KKH-35 dashboard and a separate Go/PostgreSQL backend. Work from this repository root. Start by reading README.md, docs/NEXT.md and the relevant code. Inspect git status before making edits. Preserve unrelated changes.

## Current boundaries

- At handoff frontend/index.html is the original self-contained English/Tamil prototype. It has embedded fixtures, a role switcher, local transitions and browser storage under kumari.dashboard.v3. Its display IDs and workflows differ from the backend. Keep the working visual layout and both languages when integrating screens.
- backend/ is the Go module. Run Go and backend-specific scripts from that directory. backend/api/openapi.yaml and backend/api/runtime.csv describe the local API. Check actual handlers for supported behavior. In particular the running importer accepts kw.csv.v1 CSV only. The proposed canonical event model, arbitrary JSON inputs and TNRD connectivity remain future work.
- The local web launcher exposes backend/integration/client.mjs at /integration/client.mjs. Reuse this module. Its kumari factory takes the server origin without /api/v1 and a token provider. Provide the same client as a local web asset when packaging Android later.
- Use synthetic data and test identities. Keep credentials, departmental files, session tokens and .env contents out of UI code, commits, logs, prompts and screenshots. Never read or print an existing secret just to check setup. Do not point tests at a shared database.

## Change discipline

- Implement the requested milestone in small, reviewable edits. Prefer the existing HTML, JavaScript and Go. Avoid reformatting the large HTML file, embedded font or unrelated generated files.
- Treat the server as authoritative in connected mode. Use API UUIDs. Keep identifiers separate from display codes. Keep currency in integer paise and quantities exact. Preserve unknown values. Show incomplete or stale records clearly.
- Do not silently show fixtures on API failure. Keep synthetic and connected modes distinguishable. Do not enable local-only workflow buttons for server records. In connected mode enforce authorization in the backend.
- For writes retain the same idempotency key and exact payload for a retry. Use quoted If-Match where required. On a conflict reload and show what changed. Payment reversals must never restore billable quantity.
- The API generator is backend/scripts/contract.py with backend/api/target.yaml as a base. Regenerate the running contract, CSV and embedded routes together for contract changes. Add new numbered migrations instead of editing applied ones. Keep test examples and offline reference in sync when the contract changes.
- Avoid removing database volumes, overwriting user work, committing, publishing, or pushing without a request. Keep new credentials and confidential materials out of the repository.

## Validation

- From root run python tools/check.py. On macOS or Linux use python3 if appropriate. This is a structure check.
- For web work, start python tools/dev.py web or reuse the running frontend at http://localhost:5173. Check desktop and mobile widths, both languages, errors, reloads and keyboard interaction. For API integration, also check that a disconnected server yields a visible failure.
- For backend work use go vet ./... and go test -race ./... inside backend with a compatible toolchain. Run python scripts/test-local.py there when PostgreSQL tools are available. It starts a temporary cluster. See backend/README.md for dependencies.
- Finish with a list of changes, tests actually run, results and remaining limitations. If a dependency is unavailable, state what was unverified.
