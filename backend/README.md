# Kumari Works · KKH-35 backend v0.2

Go 1.25.5, PostgreSQL 16, one executable with API, worker and administration commands. JavaScript client for the existing browser dashboard and a future Android app. This is a local reference implementation for synthetic works. Keep official records, personal details and production credentials out of it.

## Start in Windows PowerShell

Install Docker Desktop with Linux containers and Docker Compose v2, plus Python 3.11 or newer. Run from the folder containing this file. Keep the generated .env private. First build needs Internet access for images and Go modules.

```powershell
python scripts/setup.py
docker compose up -d --build
docker compose ps -a
Invoke-RestMethod -Uri 'http://127.0.0.1:8080/healthz'
$token = (docker compose exec -T api kw rotate pd).Trim()
$headers = @{ Authorization = "Bearer $token" }
$api = 'http://127.0.0.1:8080/api/v1'
Invoke-RestMethod "$api/me" -Headers $headers
Invoke-RestMethod "$api/dashboard" -Headers $headers
$work = (Invoke-RestMethod "$api/works?q=KW-001" -Headers $headers).items[0]
(Invoke-RestMethod "$api/works/$($work.id)/eligibility" -Headers $headers).items[0]
```

For Node 20+ you can also pipe the active token to the snapshot tool.

```powershell
$token | node scripts/snapshot.mjs
```

On a new installation expect 8 works, one eligible unbilled case and 37,500,000 paise (₹3,75,000). All inputs are invented demonstration records. The district identity can view and supervise. Rotate another identity only when needed. Rotation invalidates its previous token. Tokens expire after seven days.

```sh
# Linux or macOS with Compose and Python 3
python3 scripts/setup.py
docker compose up -d --build
curl --fail http://127.0.0.1:8080/healthz
docker compose exec -T api kw rotate pd | node scripts/snapshot.mjs
```

Check the initialization and service logs with `docker compose logs initialize api worker`. Stop with `docker compose down`. The data volume persists. Keep the same .env for the same volume. For a new, isolated demo use a distinct project name such as `docker compose -p kumari2 up -d` with the first stack stopped. Add the same -p option to subsequent commands. Avoid deleting volumes.

## Use the right file

| What you need | File |
|---|---|
| Step-by-step installation, modules, limitations and roadmap | [Handbook](docs/Kumari-Works-Backend-Handbook.pdf) or [Markdown](docs/handbook.md) |
| Every mounted API operation, sample identity, headers, request and response | [Offline API desk](docs/Kumari-Works-API-Desk.html) |
| Machine-readable HTTP contract and route permissions | [OpenAPI](api/openapi.yaml) and [index](api/runtime.csv) |
| Real examples recorded against this version | [HTTP fixtures](examples/http.json) and [executable journey](tests/journey.py) |
| Permissions, environment and release checklist | [Release gates](docs/gates.md) |
| Database columns, constraints, migration runner | [Core](db/001_core.sql), [runtime](db/002_runtime.sql), [runner](db/migrate.go) |
| Web and Capacitor | [JavaScript](integration/client.mjs), [SQLite design](integration/offline.sql) |
| Synthetic import | [CSV](examples/works.csv), [Excel](examples/works.xlsx), [template notes](docs/import.md) |
| Implementation test evidence | [Verification](docs/verification.md) |

Start with the current handbook. [Earlier architecture](docs/Architecture-v2.pdf), [design plan](docs/Original-plan.pdf), api/target* and examples/frontend-scenarios.json are background material only. The earlier service, authentication, storage and policy designs include features beyond this runtime. api/target.yaml is also the input to the generator, with runtime changes applied in scripts/contract.py. The server accepts the kw.csv.v1 profile. The target ingress JSON schema is for future adapters.

## Run directly without Docker

Install Go 1.25.5 or a compatible newer toolchain and PostgreSQL 16. Use a new private development database. The example assumes local peer or configured PostgreSQL authentication and a database role allowed to create a database and schema. Adapt the database URL to that role. The .env generator is for Compose only.

```sh
createdb kumari_demo
export DATABASE_URL='postgres://127.0.0.1:5432/kumari_demo?sslmode=disable'
export KW_MODE=test KW_SOURCE_FILE=examples/works.csv
export KW_ORIGIN=http://localhost:5173
go mod download
go build -o kw ./cmd/kw
./kw init >/dev/null
./kw sync
./kw api
```

Use a second terminal with the same exported variables for `./kw worker`. A third can run `./kw rotate pd | node scripts/snapshot.mjs`. Run from the repository root. Use the loopback address only for this development setup. In Windows native mode build with `go build -o kw.exe ./cmd/kw`, export via `$env:KW_MODE = 'test'`, and discard the first key bundle via `.\kw.exe init | Out-Null`.

## Test without touching the demo

Run as an ordinary OS user. The native harness needs PostgreSQL commands initdb, pg_ctl and psql on PATH, Python 3.11+, Go and a free port 18085. Install Node 20+ for the JavaScript checks. The disposable harness provides its own database.

```sh
go vet ./...
go test -race ./...
python scripts/test-local.py
python -m pip install -r scripts/requirements.txt
python scripts/contract.py
python -m openapi_spec_validator api/openapi.yaml
python scripts/reference.py
```

The Go race detector needs a compatible C toolchain. The CI workflow uses a separate fresh PostgreSQL service with tests/run.py. Never point KW_TEST_DATABASE_URL at an existing dataset. Use only synthetic fixtures with KW_RECORD_EXAMPLES. Do not record credentials or user data. The build has no runtime Python dependency.

## Current limits

No live TNRD, treasury, SSO or push connection exists. The pilot profile suppresses operational and test commands but permits local monitoring writes, imports and reports. The test workflow handles one independent cumulative line per work, simplified rules and local credits. It is unsuitable for real authorizations. The original dashboard and APK still require integration. No release keys or government credentials are supplied.
