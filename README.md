# Kumari Works · KKH-35

Open **this folder** in VS Code. It contains your original HTML dashboard, the Go backend v0.2, one Codex instruction file and a development launcher. The initial dashboard and the API run independently. Connecting the first screens is the first Codex assignment.

## Quick start on Windows

1. Install [VS Code](https://code.visualstudio.com/download), [Git](https://git-scm.com/downloads) and [Python 3.11 or newer](https://www.python.org/downloads/). Make sure the command **python** works in a new terminal. Install [Docker Desktop](https://www.docker.com/products/docker-desktop/) with Linux containers and Compose v2 to run the backend.
2. Extract the ZIP to a new folder, for example C:\Projects. In VS Code choose **File → Open Folder** and select **kumari-works**. Check that README.md, AGENTS.md, frontend, backend and .vscode are all at the top level. Review the contents before trusting the workspace.
3. Open Extensions with Ctrl+Shift+X. Install [Codex by OpenAI](https://marketplace.visualstudio.com/items?itemName=openai.chatgpt). Open its sidebar and sign in with ChatGPT. The Go and Python extensions are optional for editing. You do not need a project API key for this sign-in.
4. Open **Terminal → New Terminal**. Run the checks and save a local Git baseline below. No GitHub repository or network push is necessary.
5. Press **Ctrl+Shift+P → Tasks: Run Task → Kumari: Start project** after starting Docker Desktop. The task initializes backend/.env if missing, builds the backend, starts PostgreSQL, initializes the test data, starts the API and worker, waits for health, then serves the frontend. The first build fetches images and Go modules. Open [the dashboard](http://localhost:5173) after the launcher prints the address.
6. If Docker is not installed yet, choose **Kumari: Dashboard only**. Stop that task with Ctrl+C in its terminal before starting the full project. Use a second terminal for checks.
7. Start a local Codex conversation in this workspace. Copy the first prompt from [docs/NEXT.md](docs/NEXT.md). Inspect changes in Source Control before committing them.

## First local checkpoint

Run in PowerShell in the freshly extracted folder. If you already have a Git repository, preserve its history and skip git init. Keep keys, .env files and private data out of Git.

```powershell
git --version
python --version
python tools/check.py
git init -b main
git add .
git status --short
```

Review the staged files. If Git needs an author identity, set your chosen name and email with git config user.name and git config user.email for this repository. Then run the following.

```powershell
git commit -m "Baseline dashboard and Go backend v0.2"
git switch -c feature/connect-dashboard
```

## Commands from the root

| VS Code task after Kumari | Terminal equivalent | Effect |
|---|---|---|
| Check project | python tools/check.py | Verify layout, task paths, API inventory and example data |
| Dashboard only | python tools/dev.py web | Serve the original UI on port 5173 |
| Start project | python tools/dev.py start | Start Compose and the dashboard. Ctrl+Shift+B also runs this task |
| Start or rebuild backend | python tools/dev.py backend | Rebuild Go and restart services independently of the UI |
| Check running services | python tools/dev.py status | Check the page and API health from a second terminal |
| Backend logs | python tools/dev.py logs | Inspect the latest initializer, API and worker logs locally |
| Stop backend | python tools/dev.py stop | Stop the project’s containers. Retain the named database volume |
| Test backend (native tools) | python backend/scripts/test-local.py | Run the isolated tests with PostgreSQL commands and Go installed locally |

On macOS or Linux, use python3 in the terminal. The tasks already select python3 there. The launcher serves only the frontend folder and one client module from the backend. Access the page through **http://localhost:5173** to match the development CORS configuration. The API health check is **http://127.0.0.1:8080/healthz**. Ctrl+C stops the local frontend. Use Stop backend separately.

## Verify real data in the local API

In a second PowerShell terminal at the project root run this optional command sequence. It rotates the local synthetic **pd** credential, which invalidates any earlier pd session. It keeps the new token in this PowerShell session. Do not paste it into Codex, commit it or embed it in HTML.

```powershell
$token = (docker compose -p kumari-works-dev -f backend/compose.yaml exec -T api kw rotate pd).Trim()
$headers = @{ Authorization = "Bearer $token" }
Invoke-RestMethod 'http://127.0.0.1:8080/api/v1/dashboard' -Headers $headers |
  Select-Object works,eligibleUnbilled,unbilledPaise
Remove-Variable token,headers
```

Expect 8, 1 and 37500000 respectively on a fresh database. The last number is paise. After 48 hours the sample may go stale. Investigate the watermark before trusting a new claim. The HTML has a separate set of sample records until milestone 1 is implemented.

## Where to work

| Location | Use |
|---|---|
| [AGENTS.md](AGENTS.md) | Project instructions and verification for Codex |
| [docs/NEXT.md](docs/NEXT.md) | First assignment, later milestones and review prompt |
| [frontend/index.html](frontend/index.html) | Original KKH35_Kumari_Works_Dashboard(2).html, unchanged at handoff |
| [backend/README.md](backend/README.md) | Native Go and PostgreSQL setup and test instructions |
| [backend/api/openapi.yaml](backend/api/openapi.yaml) | Current API contract. The target files describe earlier plans |
| [backend/integration/client.mjs](backend/integration/client.mjs) | Shared JS adapter exposed at /integration/client.mjs during local development |
| [API desk](backend/docs/Kumari-Works-API-Desk.html) | Open the file in a browser for offline examples |
| [Handbook](backend/docs/Kumari-Works-Backend-Handbook.pdf) | Backend walkthrough and limitations |
| [Pilot checklist](backend/docs/gates.md) | Government access, validation and release requirements |
| .github/workflows/ci.yml | Backend CI moved to this repository’s root and adjusted for backend/ |

## Working with the existing files

The ZIP already includes both earlier components. Keep newer edits in your own copy and merge them with Git before replacing anything. No nested Git repository is needed. The old backend-only SHA256SUMS file has been omitted because setup files moved. The Go code, database migrations, API documents and integration client are preserved.

The root launcher uses Compose project **kumari-works-dev**, separate from the old **kumari-local** stack. Stop an earlier stack using port 8080 before starting this one. Use the root commands consistently to avoid starting a second database. Keep backend/.env with its matching local volume. The setup script preserves any existing .env. This ZIP contains no generated .env or seeded login credentials.

The setup uses Python standard library for local web serving. You can run the UI and containerized backend without Vite, React, npm, Android Studio, or a local Go installation. For native backend tests, install Go 1.25.5 or a compatible newer toolchain, PostgreSQL 16 commands on PATH and Node 20+ for the client checks. See backend/README.md for the full native path.
