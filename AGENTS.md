# Kumari Works · repository instructions

Start at the repository root. Read [README.md](README.md), [NEXT.md](docs/NEXT.md) and the code relevant to the task. Inspect Git status and preserve unrelated changes.

## Application boundaries

- The bilingual web app in `frontend/` uses the Go API for all domain reads and commands. Keep English and Tamil, responsive layouts and visible loading, empty, stale, unauthorized and disconnected states. Do not introduce browser fixtures or local workflow transitions.
- Reuse `backend/integration/client.mjs`, served at `/integration/client.mjs` by the launcher. Its factory takes the API origin without `/api/v1` and a token provider. Keep authentication in memory in the browser.
- Use synthetic data and test identities only. Keep credentials, tokens, departmental files and `.env` contents out of code, commits, logs and screenshots. Run tests against disposable databases. Preserve existing volumes.
- Run Go and backend-specific commands from `backend/`. Check `api/openapi.yaml`, `api/runtime.csv` and the handlers for runtime behavior. The register adapters share the versioned mapping described in [import.md](backend/docs/import.md).

## Changes and verification

- Keep API UUIDs separate from display codes. Preserve exact quantities, integer paise and unknown values. Escape server text. Authorization belongs in the backend.
- On an uncertain write, retry with the same idempotency key and exact payload. Send quoted `If-Match` where required. Reload and show stale-version conflicts. Payment reversals must never restore billable quantity.
- Regenerate OpenAPI, the runtime CSV and the embedded routes together using `backend/scripts/contract.py` and its base `backend/api/target.yaml`. Add numbered migrations for schema changes and preserve applied files.
- Run `python tools/check.py` from the root. For backend edits run `go vet ./...`, `go test -race ./...` and the disposable local test harness when dependencies are available. For web edits exercise both languages, desktop and mobile layouts, failures, reloads and keyboard access. The [README](README.md) lists the browser journey command.
- Report tests actually run and any unverified behavior. Commit, merge, push or deploy only within the user's requested scope.
