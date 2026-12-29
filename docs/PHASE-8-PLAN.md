# Phase 8 · Capacitor APK: current state, decisions, plan and exit checks

Written 29 Dec 2026, after the Phase 3 completion commits (`a1945e8`, `fcf51db`, `8d823e2`, `15f888a`). Read `docs/HANDOVER.md` and `docs/PHASES-3-8-PLAN.md` (section 4 onwards, T8) first. Facts below were checked on this machine on that date; re-check anything that matters before acting.

## 1. Goal and exit criteria

Goal: the same web app runs as an Android APK on a physical phone, talks to the HTTPS API, works through short interruptions, and never leaks one account's data to another.

Exit criteria (all must hold; anything not run is reported as "not verified", never as passed):
1. `mobile/` builds a debug APK from the repository with one command, with no secret in the output.
2. The APK loads `index.html` and `integration/client.mjs` from local assets, not from a dev server.
3. Sign-in to the HTTPS API works on the device; a wrong password is refused visibly.
4. The register, a work file, a claim action and a measurement check work on the device, in English and Tamil.
5. Interruption: airplane mode during an evidence upload, then restore; the upload resumes from the last received byte with the same keys and the record is not duplicated.
6. Offline: the cached register is shown with a clear "last refreshed" time; write actions are disabled offline, except queued evidence upload; approvals and money actions require an online recheck.
7. Account isolation: sign in as account A, cache data, sign out (logout wipes the cache and the token), sign in as account B; no A data is visible to B.
8. Layout on the device: no phone frame, safe-area insets respected, no horizontal overflow at the device's width.
9. No secret in the APK (`strings` on the APK finds no password, TOTP secret, token or `.env` value).

## 2. Current state (checked 29 Dec 2026)

| Item | State | Evidence |
|---|---|---|
| `mobile/` directory | Does not exist | `git ls-files mobile` empty |
| Capacitor packages | Not installed in the repo. Registry reachable. Latest: `@capacitor/core`, `@capacitor/android`, `@capacitor/cli` 9.2.1. Android peer: `@capacitor/core ^9.2.0`. CLI engines: `node >=24.0.0` | `npm view` via the Node 24 install |
| Node | v24.22.3 at `C:\Users\LOUJAN B\AppData\Local\Author Software\nvm\installs\v24.22.3\node.exe` | `node -e` |
| npm | Blocked when called as `npm` or `npx` on the PATH (environment wrapper message "NVM blocked package-manager execution"). Works when called directly: `node .../node_modules/npm/bin/npm-cli.js` (npm 11.19.1) | run check |
| Network | Reachable: `registry.npmjs.org`, `dl.google.com` (Android SDK repository), `services.gradle.org` all return 200 | `curl` |
| Android SDK | Not installed. `ANDROID_HOME=C:\Android\sdk` is set, but the folder does not exist | `Test-Path` |
| Android Studio | Installed: `C:\Program Files\Android\Android Studio`, build `AI-261.26222.65`. Bundled JBR is OpenJDK 25.0.3 at `jbr\bin\java.exe` | `java -version` |
| Host `java` on PATH | Not present | `command -v java` |
| Physical Android device | Not available to the agent. Needs the user | — |
| Emulator | Not checked: needs hardware virtualisation (Windows Hypervisor Platform or HAXM) and disk space | not yet checked |
| Web app | `frontend/index.html` loads `/integration/client.mjs` with an absolute path (`liveSDK??=await import('/integration/client.mjs')`), so the module must sit at `integration/client.mjs` at the root of the web assets | `index.html` live module |
| API origin in the web app | `live.origin` defaults to `http://127.0.0.1:8080`; the user enters the origin on the connect sheet | `index.html` |
| CORS on the API | One exact origin, from `KW_ORIGIN` (`service.go`, around line 210). The APK origin will be `https://localhost` by default in Capacitor, which must be allowed | `service.go` |
| TLS rule in the client | `client.mjs` refuses non-HTTPS origins except `localhost` and `127.0.0.1` (line 4). A LAN test address on a phone must therefore be HTTPS | `backend/integration/client.mjs` |
| Offline cache | Proposal only in the plan ("integration/offline.sql as proposal"). Verify whether the file exists before relying on it | `docs/INTEGRATION-PLAN.md` |
| Durable upload | The evidence upload resume state (`liveUp`) is held in memory. A restart of the page loses it. The client's `upload()` resumes from `receivedBytes` if the server still holds the artifact (valid for one hour, `expires_at`) | `index.html`, `documents.go` |
| Phone layout | The phone frame is turned off on touch devices by the media query `(hover:hover) and (pointer:fine)`. Safe-area insets are in the CSS (per the previous handover). Not checked on a device | `index.html` |
| Push, antivirus | Not in the APK scope. Pilot evidence upload is refused by the server until antivirus integration is approved | `documents.go` |

Known consequences of the table:
- The APK cannot reach `127.0.0.1:8080` on the phone; `127.0.0.1` on a phone is the phone itself. A test API must be reachable from the phone over HTTPS.
- The API's single-origin CORS rule must allow the APK's origin. This is a backend change, see decision D3.
- Java 25 is the bundled JBR. Android Gradle Plugin versions have JDK requirements. The build must use a JDK the chosen Gradle and AGP support. Decision D5.

## 3. Decisions (each needs the user's confirmation unless noted; defaults are recommended)

D1. **Where the Android SDK lives.** Default: `C:\Android\sdk` (matches the existing `ANDROID_HOME`). Install with the command-line tools package (`cmdline-tools;latest`), then `platform-tools`, `platforms;android-<API>`, `build-tools;<version>`. Needs roughly several GB of disk. Needs the user's go-ahead because it is a large download.

D2. **Which Android API level.** Default: the API level required by the Capacitor 9 Android template (read `mobile/android/variables.gradle` after `cap add android`; set `compileSdk` and `targetSdk` from it). minSdk: as the template sets it. Do not guess the number here; read it from the generated template.

D3. **The API origin for the phone.** Options:
  - (a) A private HTTPS host reached from the phone (recommended, matches plan decision 4).
  - (b) A LAN HTTPS endpoint on the developer machine with a self-signed certificate installed on the phone (test only).
  Either way the backend's CORS must allow the APK origin. Recommended: change `KW_ORIGIN` to accept a comma-separated list, or add `KW_ORIGINS`, as a small backend change with a Go test. Needs the user's agreement because it changes configuration semantics. Record it as a new migration only if it touches the database; it should not.

D4. **Offline data store.** Default: `@capacitor-community/sqlite` (SQLite on the device, one database per account, file name derived from the officer ID hash, not the username). Alternative: IndexedDB in the WebView (less robust under low storage). Decision needed before T8.4.

D5. **JDK and Gradle.** Default: use the Gradle wrapper the Capacitor template generates, and a JDK the wrapper and AGP support. If the bundled JBR 25 is not supported, install JDK 21 with Android Studio's SDK Manager or set `JAVA_HOME` to a JDK 21 path. Verify by running `./gradlew --version`.

D6. **Signing.** Debug APK for testing only. Release keystore is created outside the repository (for example `%USERPROFILE%\kw-keys\`), never committed, never printed. Release signing is not part of this phase unless the user asks.

D7. **Device for testing.** Needs the user: one physical Android phone with USB debugging, or a confirmed emulator. Without a device, every device check (section 1 items 3–8) is reported as not verified.

D8. **Scope of the APK.** Default: connected read-only screens plus the Phase 3 writes and the Phase 5 import screens, the same as the web app. No push, no antivirus, no change to the sign-in model. Demo mode stays in the APK and stays labelled demo.

## 4. Architecture

```
Kumari-works/
  frontend/index.html          source of truth (unchanged by Phase 8)
  backend/integration/client.mjs   source of truth (unchanged by Phase 8)
  mobile/                       new, Phase 8 only
    package.json                 Capacitor 9.x dependencies, scripts
    capacitor.config.ts          appId, appName, webDir, server settings
    scripts/sync-web.mjs         copies the two files into mobile/www, verifies hashes
    www/                         generated, git-ignored
      index.html                 copied from frontend/index.html
      integration/client.mjs     copied from backend/integration/client.mjs
    android/                     generated by `cap add android`; commit the template, ignore build outputs
    README.md                    how to build, what to test, where secrets must not go
```

Rules for the copy step:
- The copy is generated. It is never edited by hand. A check fails the build if `www/index.html` differs from `frontend/index.html`.
- `mobile/www/` is ignored by git. Build outputs under `mobile/android/app/build/` and `.gradle/` are ignored.
- `mobile/android/local.properties` (SDK path) is ignored.
- No file under `mobile/` contains a token, password, TOTP secret, API origin credentials or `.env` content.

Runtime rules in the APK:
- `live.origin` is set by the user on the connect sheet, as in the web app; it must be HTTPS unless it is `localhost` or `127.0.0.1` (client rule).
- The bearer token stays in memory only, as now. Offline data is stored in the SQLite database for that account (D4), encrypted at rest if the SQLite plugin supports it; if not, this is a stated limitation and is reported.
- Logout calls `POST /session/logout` when online, then deletes the account database and clears memory. Offline logout deletes the local data and marks the revocation to send later.

## 5. Work breakdown (each step is one commit unless noted)

**T8.0 · Decisions** (no commit). Get D1, D3, D4, D5, D7 answered. Record the answers in this file's section 3.

**T8.1 · Install the Android SDK** (no commit; environment). After D1 is confirmed:
1. Download `commandlinetools-win` from `dl.google.com`, unzip to `C:\Android\sdk\cmdline-tools\latest\`.
2. Run `sdkmanager --licenses` (accept by typing `y`; do not script blind acceptance without reading the licence list).
3. Install `platform-tools`, `platforms;android-<API from D2>`, `build-tools;<version>`.
4. Check: `adb version`, `sdkmanager --list_installed`.
Record the installed versions in this file.

**T8.2 · Scaffold `mobile/`** (commit: `mobile: capacitor scaffold, sync script and build notes`)
1. `mkdir mobile`; `package.json` with `@capacitor/core`, `@capacitor/android`, `@capacitor/cli` at 9.x (exact versions pinned).
2. Install with the Node 24 npm CLI called directly (see section 2).
3. `npx cap init` values: appId `local.kumari.works` (not a real published id; confirm with the user), appName `Kumari Works`, webDir `www`.
4. `npx cap add android`.
5. `scripts/sync-web.mjs`: copy the two source files, check the hash of `www/index.html` equals `frontend/index.html`, fail if not.
6. `.gitignore` entries for `www/`, `android/app/build/`, `android/.gradle/`, `android/local.properties`.
Acceptance: `node scripts/sync-web.mjs` runs; `cd android && ./gradlew assembleDebug` produces `app-debug.apk` (run once, record the output and time).

**T8.3 · Web asset check in the APK** (commit with T8.2 or after)
- The APK must load `index.html` and `/integration/client.mjs` from `www/`. Check with `adb logcat` on a device, or with the Capacitor local server in a dev run (`npx cap run android` on a device). Record the result.
- Check the Capacitor origin: default `https://localhost`. This origin goes into D3's CORS list.

**T8.4 · Backend: allow the APK origin** (only if D3 = a list of origins)
- Change `KW_ORIGIN` handling in `backend/internal/service/service.go` to accept a comma-separated list; add a Go test; `go vet`, `go test -race`, the suite on a fresh database.
- This is not a contract change (no operation added). Do not regenerate the contract unless the OpenAPI text changes.
- Commit separately: `backend: allow more than one CORS origin`.

**T8.5 · Phone-reachable HTTPS API for testing** (environment, no commit)
- Option A (recommended): a private HTTPS host. Option B: a LAN HTTPS endpoint with a self-signed certificate installed on the phone. Record which option and the host name in this file (not the certificate key).

**T8.6 · Offline store and durable upload** (commit per step)
1. Add the SQLite plugin (D4). Create one database per account, named from a hash of the officer ID.
2. Cache the register page, the dashboard summary and work files read by the connected screens. Store `asOf` and `lastRefresh` with each record; show them.
3. Offline banner; write buttons disabled except evidence upload.
4. Evidence upload state moves from `liveUp` (memory) to the database: artifact ID, file hash, offset keys. A restart resumes from `receivedBytes` (`GET /artifacts/{id}`), with the same keys.
5. Approvals and money actions: always require an online recheck (`GET /claims/{id}` version check) right before sending; if offline, refuse with "Connect to approve".
6. Logout and account isolation: delete the account database; test with two accounts.

**T8.7 · Device test script** (commit: `mobile: device test checklist and adb helper`)
- `mobile/DEVICE-TEST.md`: the checklist in section 1, one line per check, with a place to record the result, the device model, Android version and APK hash.
- `mobile/scripts/device-check.sh` (optional): installs the debug APK with `adb install -r`, starts the app, captures a logcat tail with personal data filtered out. No screenshots with secrets.

**T8.8 · Run on the device** (environment; needs D7)
- Run the checklist. Record each result as PASS, FAIL (with the error), or NOT RUN (with the reason). Do not mark a check passed unless it was run.
- Airplane-mode interruption check: start an evidence upload, enable airplane mode, disable it, confirm the upload completes with one artifact.

**T8.9 · Report and handover update**
- Update `docs/INTEGRATION-PLAN.md` progress log and `docs/HANDOVER.md`.
- The report to the user lists: APK build output and size, device model and Android version, checklist results, what was not run and why.

## 6. Verification commands (run from the repository root unless noted)

- `python tools/check.py` (structure check; add `mobile/` checks if the check script is extended).
- `node mobile/scripts/sync-web.mjs` (hash check of the copied files).
- `cd mobile/android && ./gradlew assembleDebug` (builds the APK; needs D1, D5).
- `./gradlew testDebugUnitTest` if unit tests are added.
- `aapt dump badging` or `apkanalyzer` on the APK (package name, SDK levels).
- `unzip -p app-debug.apk assets/public/index.html | sha256sum` equals `frontend/index.html` hash (confirms the shipped page is the reviewed page).
- Secret scan: search the unpacked APK for the test username, password and secret strings used in the browser tests; expect none.
- Browser checks still run against the web app (`tools/ui_journey.py`, `tools/ui_smoke.py`). The APK does not replace them.

## 7. Risks

- Android SDK download is large and may stall. Retry is safe; the installer is idempotent.
- The bundled JBR 25 may not be accepted by the template's Gradle. Use JDK 21 (D5).
- `dl.google.com` and `services.gradle.org` were reachable at the time of checking; a proxy or firewall could change that.
- Single-origin CORS on the API blocks the APK until T8.4.
- HTTP is refused outside localhost by the client. A phone test needs HTTPS (D3).
- Pilot upload is refused by the server; evidence upload in the APK works only against a test-mode API. Do not present this as pilot-ready.
- The phone cannot reach the developer's `127.0.0.1`.
- A physical device is required for the final checks. Without it, the phase is not complete.

## 8. Questions for the user (needed before T8.1)

1. D1: may I download the Android SDK (several GB) into `C:\Android\sdk`?
2. D7: will you connect an Android phone with USB debugging, or should I use an emulator (I will first check whether this PC supports hardware virtualisation)?
3. D3: which API host should the phone use, and may I change the CORS origin setting to accept a list?
4. D4: is an encrypted local database acceptable, or should offline data be limited to the register summary only?
5. The app ID `local.kumari.works`: confirm or give the id to use.
