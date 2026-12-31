# Kumari Works · KKH-35

Kumari Works is a bilingual web app for monitoring Kanniyakumari works, verifying billable quantities, routing claims and reconciling payments. The browser uses the local Go API and PostgreSQL for all business data and actions. The local stack comes with synthetic records and test identities.

## Run locally

Install Python 3.11 or newer and Docker with Linux containers and Compose v2. From the repository root run the following, then open the dashboard. The first build downloads images and Go modules.

```sh
python tools/check.py
python tools/dev.py start
```

- Open [the app](http://localhost:5173). Use this exact web origin for the development CORS settings.
- For a first look, run the command below in a private terminal. Copy the output into **Use a test token**. Rotation replaces the previous test token for `pd`. Keep the token out of chat, source files, logs and screenshots.
- For development-only credential fixtures, use `kw enroll <subject> <username>` through the same local Compose service. Supply the password through stdin and add the resulting private setup key as a time-based entry in your authenticator.

```sh
docker compose --env-file backend/.env -p kumari-works-dev -f backend/compose.yaml exec -T api kw rotate pd
```

Use `python3` on systems where that is the Python command. In VS Code, **Kumari: Start project** runs the same launcher. It prepares local configuration, starts PostgreSQL, initializes the synthetic register and starts the API and worker before serving the UI. Keep the generated `backend/.env` private and with its matching database volume.

| Command from the root | Use |
|---|---|
| `python tools/dev.py web` | Serve the API-backed web UI when the backend is already running |
| `python tools/dev.py backend` | Build and start the API, worker and database |
| `python tools/dev.py status` | Check the web server and API reachability |
| `python tools/dev.py logs` | Inspect local initializer, API and worker logs |
| `python tools/dev.py stop` | Stop the Compose stack and retain its database volume |

Ctrl+C stops the web launcher. Use the separate stop command for Compose. The root launcher uses the Compose project `kumari-works-dev`. Use it consistently if you also have the standalone `kumari-local` stack.

## Pilot authentication

The [pilot authentication guide](docs/AUTHENTICATION.md) covers the HTTPS setup, administrator bootstrap, officer invitations, recovery and physical phone testing with Google Authenticator. Use the local Compose commands above for the synthetic development stack.

For a private HTTPS pilot on this laptop, see [the local pilot guide](docs/LOCAL-PILOT.md). Run `python tools/pilot.py start`, `status`, `verify` and `stop` from the root. It uses its own database volume and does not touch the development stack.

## Verify a change

Run `python tools/check.py` from the root. For backend work run `go vet ./...` and `go test -race ./...` from `backend/`. The commands below use a temporary PostgreSQL cluster and require Go, PostgreSQL tools and Python. Node 20+ enables the JavaScript client checks. For the UI journey, install the Python Playwright package, set `KW_BROWSER` to the Chromium executable, and stop any web launcher on port 5173. The HTTPS pilot browser journey also needs OpenSSL and free ports 18087 and 18443. Each command creates a separate database.

```sh
python backend/scripts/test-local.py
python backend/scripts/test-local.py --ui
python backend/scripts/test-local.py --pilot
```

Use [the backend setup guide](backend/README.md) for toolchain details and [the handover](docs/HANDOVER.md) for the test inventory. A fresh synthetic register has eight works. Eligibility and balances change as the sample ages or through test workflows.

## Project references

- Product scope and next work are in [NEXT.md](docs/NEXT.md).
- The generated API contract and route permissions are in [OpenAPI](backend/api/openapi.yaml) and [runtime.csv](backend/api/runtime.csv).
- The local web launcher serves the shared [JavaScript client](backend/integration/client.mjs) at `/integration/client.mjs`.
- The [import guide](backend/docs/import.md) describes the supported register formats, mapping and reviewed publication.
- The [pilot gates](backend/docs/gates.md) cover the checks for departmental use.
