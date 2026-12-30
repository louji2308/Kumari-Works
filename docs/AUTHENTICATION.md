# Pilot accounts and phone testing

Use an authorized HTTPS pilot host and dedicated test officer accounts provisioned through the real enrollment flow. The same URL must reach both the web app and its API from the phone.

## Configure the pilot

Start with a fresh pilot PostgreSQL database. The local Compose launcher and the test harness use a separate development profile and synthetic fixtures. Use the backend binary from the same revision as the deployed web app.

Set these values in the service's private runtime configuration and in the trusted operator environment used to initialize it. Generate the TOTP encryption key with `openssl rand -base64 32` in a private terminal. Put the database URL and key in the host's secret store. Back up the encryption key securely alongside the database recovery plan. Restoring the database requires the matching key to read existing authenticator enrollments.

| Setting | Value |
|---|---|
| `KW_MODE` | `pilot` |
| `KW_ORIGIN` | The exact public HTTPS origin, such as `https://works.example.org`. Use the scheme, hostname and any nondefault port, with no path or trailing slash. |
| `KW_LISTEN` | `127.0.0.1:8080` when the TLS proxy runs on the same host |
| `DATABASE_URL` | Connection string for the pilot PostgreSQL database |
| `KW_SECRET_KEY` | A private base64-encoded key generated from 32 random bytes |

Configure a trusted HTTPS proxy with a certificate the phone trusts. Serve `frontend/` at the site root and `backend/integration/client.mjs` at `/integration/client.mjs`. Proxy `/api/v1/*` and `/healthz` to the private Go listener with their paths intact. Keep PostgreSQL and the Go listener private. The web app uses the HTTPS site's origin for authentication. Configure the edge, observability tools and access logs to omit request and response bodies, `Authorization` headers, passwords, OTPs, invitations, enrollment keys and session tokens. Restrict administrative shell access to trusted operators. At the HTTPS edge, rate-limit public authentication requests per client IP. The API uses the direct peer address for its broader rate limit and does not trust client-supplied forwarding headers.

For a reverse proxy on the same host, a Caddy site block can serve the app and API from one trusted HTTPS origin. Replace the hostname and paths with those of the authorized pilot host, and make both folders readable by Caddy. The hostname must resolve from the phone, with a certificate the phone already trusts.

```caddyfile
works.example.org {
    header {
        Referrer-Policy "no-referrer"
        X-Content-Type-Options "nosniff"
        Content-Security-Policy "default-src 'self'; connect-src 'self'; img-src 'self' blob: data:; style-src 'self' 'unsafe-inline'; font-src 'self' data:; frame-ancestors 'none'; form-action 'self'; base-uri 'none'"
    }
    @api path /api/v1/* /healthz
    handle @api {
        reverse_proxy 127.0.0.1:8080
    }
    handle /integration/client.mjs {
        root * /srv/kumari/backend
        file_server
    }
    handle {
        root * /srv/kumari/frontend
        file_server
    }
}
```

From the repository root, run the following in a private terminal with pilot configuration loaded. Use the actual approved administrator username in place of `pilot-admin`.

```sh
cd backend
go build -o /tmp/kumari-kw ./cmd/kw
/tmp/kumari-kw init
/tmp/kumari-kw bootstrap-admin pilot-admin
```

Run `/tmp/kumari-kw api` as the API process with the same environment. For a managed deploy, install the binary at the service's configured path. Check `https://works.example.org/healthz` on the actual host for an HTTP 200 and `ok`, then open the site on the phone. A health check only confirms the proxy can reach the API.

Bootstrap can succeed once per database. It prints a JSON invitation and its expiration time. Keep the terminal output private and use the invitation promptly. The administrator uses the same **Set up account** flow as other users and has self-service and identity management permissions. A separate, departmentally approved account supplies any business role. Bootstrap is the single identity-administrator creation path. Secure the first administrator's password and authenticator under the department's custody procedure. The officer recovery screen manages officer accounts. Establish an approved recovery procedure for loss of the bootstrap administrator’s credentials before using the pilot with real accounts.

Pilot uses the existing domain permissions and pilot route restrictions. The local fixtures, CLI `kw enroll` and CLI `kw rotate` are for `KW_MODE=test`. The HTTPS sign-in screen uses credentials and an authenticator code.

## Invite an officer

1. Sign in with the separate identity administrator account and open **Officer accounts**.
2. Enter the approved username, display name and role. Select **District-wide access** for an approved district assignment and leave blocks and schemes unselected. For a restricted assignment, select the approved blocks and/or schemes. Set an approval limit in paise if the assignment requires one. Select **Create account**.
3. Open the new account, select **Issue enrollment invitation**, enter the reason and submit. Copy the one-time invitation when the app displays it. It expires after 30 minutes. Verify the recipient and send the code once through an approved secure channel. Send the plain site URL separately. Do not place the code in a URL, SMS, screenshot or external QR generator.
4. The officer goes to the site and selects **Set up account**. Enter the **Invitation code** and select **Continue**. The officer keeps the password and authenticator setup key private.

## Verify on a physical phone with Google Authenticator

Use an actual iPhone or Android phone with Google Authenticator installed. Turn on automatic date and time in the phone settings. Use the approved HTTPS deployment or a private test link supplied by the operator that routes to this pilot app. Sign in to any preview access gate before opening the app, if the operator uses one.

1. Open the site in Safari on iPhone or Chrome on Android. Confirm that the address is the approved HTTPS hostname and that the browser accepts its certificate. Select **Set up account**. For same-phone setup, enter the invitation code and select **Continue**. For QR setup, complete this step on a trusted second screen instead.
2. Add the Kumari Works account to Google Authenticator using one of these paths.
   - **Same phone:** Keep the setup page open in the browser. In Google Authenticator, tap **+** and choose **Enter a setup key**. Enter a label that identifies the account, enter the setup key displayed by Kumari Works and select **Time based**. Return to the setup page.
   - **Second screen:** Leave the setup QR visible on the trusted second screen. In Google Authenticator on the phone, tap **+**, choose **Scan a QR code** and point the camera at the QR shown by Kumari Works. Finish enrollment on the computer and perform sign-in on the phone. Run this with a separate test invite if the same-phone path has already been used.
3. Choose a unique **New password** of at least 12 characters, enter the current six-digit **Authenticator code** and select **Activate account**. If the countdown is near the end, use the next code. The setup code is consumed on successful verification. Wait for a new code before the first sign-in.
4. On the phone, enter the officer's username, password and the new six-digit code. Verify the officer can open their assigned views and cannot open **Officer accounts**. When scoped synthetic records are available, verify that results include the approved jurisdiction and exclude a record from another jurisdiction.
5. Sign out and verify that reopening a protected view asks for sign-in. Sign in with a new authenticator code, reload the browser tab and verify that the app requires sign-in again. The browser holds the bearer token in memory. The server session has an eight-hour absolute limit and a 20-minute idle limit.
6. Use a dedicated test officer with an active phone session while the identity administrator uses a separate browser session. Select **Suspend account**, give a reason and confirm. Navigate to another protected view on the phone and verify the session is rejected. Select **Restore account**, give a reason and confirm. Verify the account returns to pending setup and the retired credentials fail. Issue a new enrollment invitation, complete setup and sign in again on the phone.
7. From the admin session, select **Issue recovery invitation**, give a reason and confirm. Verify that the active phone session is rejected again. Use the recovery invitation with a new password and a fresh Google Authenticator entry. Complete setup, wait for a new code and sign in. After signing out, verify that the password from before recovery fails with a current code from the new entry. Verify that a current code from the retired entry fails with the new password. Remove the retired entries from the test phone after the checks.

If Google Authenticator codes fail just before they change, wait for the next code and submit promptly. If they still fail, check automatic time and select the entry for the correct enrollment. For an expired or lost invitation or an interrupted recovery, contact the identity administrator for a fresh invitation.

## Recovery and access changes

Verify the officer's identity through the approved administrative process before issuing any recovery invitation. Initiating recovery revokes active sessions and retires the old password and authenticator secret. The officer sets up both again from the fresh invitation. If the recovery invitation expires or is lost, issue a fresh enrollment invitation for the pending account. Suspension blocks access and revokes sessions and credentials. **Restore account** returns the officer to pending setup. Issue a fresh enrollment invitation so the officer can set up a password and authenticator before signing in. Access edits revoke existing sessions so the officer receives the updated permissions at their next sign-in.

Record approvals and test results without saving credentials, invitation codes, authenticator codes, QR images, setup keys or session tokens.

## Verification status

The disposable HTTPS Chromium pilot test can be run with `KW_BROWSER` set and `python backend/scripts/test-local.py --pilot`. It uses an isolated certificate, a fresh database, and the same browser and API flows as the pilot. The physical-phone procedure is an acceptance checklist. A browser harness, automated TOTP check or desktop preview does not verify Google Authenticator on a real device. Record the deployed revision, date, device and OS, browser, enrollment method and result for each step after running it on the phone. Until then, label physical-phone sign-in and recovery as pending. The [project verification commands](../README.md#verify-a-change) cover local checks and disposable test journeys.

The sign-in screen uses the established Kanniyakumari artwork and the [Tamil Nadu government emblem](https://commons.wikimedia.org/wiki/File:Seal_of_Tamil_Nadu.svg). It loads both assets locally.
