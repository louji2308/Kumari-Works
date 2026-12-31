# Local HTTPS pilot on this laptop

An isolated pilot of the real authentication lifecycle, run on the laptop with Docker. It has its own database volume (`kumari-pilot-db`), image (`kumari-pilot:local`) and Compose project (`kumari-pilot`). It never touches the development stack (`kumari-works-dev`, `kumari-works-dev_kw-data`, `kumari-local:dev`). No domain, public host or external service is used.

Private material lives in `.local/pilot/` (git-ignored, readable only by your Windows user):

| File | Purpose | Handling |
|---|---|---|
| `pilot.env` | Database password, TOTP encryption key, origin | Secret. Back up with the database. Losing the key makes existing authenticator enrollments unreadable. |
| `admin-invitation.json` | First administrator invitation | Secret and single-use. Expires after 30 minutes. |
| `tls/ca.crt` | Pilot certificate authority | Public. Install on the phone. |
| `tls/ca.key`, `tls/pilot.key` | CA and server private keys | Secret. Never copy to the phone. |

## Commands

Run from the repository root.

```sh
python tools/pilot.py setup          # create private settings, CA and certificate (idempotent)
python tools/pilot.py trust          # trust the CA for your Windows user only
python tools/pilot.py start          # build, start and wait for HTTPS
python tools/pilot.py status         # containers, HTTPS health, database mode
python tools/pilot.py verify         # HTTPS, static asset, API and database checks
python tools/pilot.py invite-admin   # issue the first administrator invitation to a private file
python tools/pilot.py logs
python tools/pilot.py stop           # stop containers; keeps kumari-pilot-db
```

`stop` never removes volumes. Resetting the pilot means deleting `kumari-pilot-db` by name, which is a deliberate step. Never use `docker compose down -v`, `docker volume prune` or any command that names `kumari-works-dev_kw-data`.

## Address

The pilot origin is `https://<laptop LAN IP>:8443`. Use this exact address on the laptop and on the phone. `localhost` will not work, because the server only accepts its configured origin. If the Wi-Fi address changes, run `python tools/pilot.py setup` and then `start` again. The certificate is reissued automatically. The pilot CA does not change, so the phone keeps trusting it.

## Trust and firewall

- The laptop trusts the pilot CA for your Windows user only. The CA is limited by name constraints to loopback, private IPv4 ranges and `localhost`.
- The Wi-Fi network is marked **Public** in Windows, which blocks inbound connections from other devices. If the phone cannot reach the health page, run this once in an **elevated** PowerShell window. It allows only the local subnet:

  ```powershell
  New-NetFirewallRule -DisplayName "Kumari Works pilot HTTPS (LAN)" -Direction Inbound -Protocol TCP -LocalPort 8443 -RemoteAddress LocalSubnet -Action Allow -Profile Public
  ```

  Remove it when the pilot ends:

  ```powershell
  Remove-NetFirewallRule -DisplayName "Kumari Works pilot HTTPS (LAN)"
  ```

## Phone setup

1. Keep the phone's Wi-Fi hotspot on and the laptop connected to it. Install Google Authenticator and turn on automatic date and time.
2. Copy only `.local/pilot/tls/ca.crt` to the phone, for example over a USB cable. Do not copy any `.key` file.
3. On Android, open Settings, search for "CA certificate", and choose the install option for CA certificates. Select `ca.crt`. Menus differ by manufacturer.
4. Open `https://<laptop LAN IP>:8443/healthz` in Chrome on the phone. The page should show `ok` with no certificate warning. If it does not, see Trust and firewall above.
5. On the laptop, open `https://<laptop LAN IP>:8443/`, select **Set up account**, paste the invitation code from `admin-invitation.json` and select **Continue**. Keep the QR code visible on the laptop screen.
6. On the phone, open Google Authenticator, tap **+**, choose **Scan a QR code** and scan the QR on the laptop. Enter a unique **New password** of at least 12 characters, type the current six-digit code and select **Activate account**. The invitation is consumed on success.

The invitation expires 30 minutes after it is issued. If it has expired, run `python tools/pilot.py invite-admin` again. The command refuses while an invitation is still active.

## Verification record

Checked on the laptop with `python tools/pilot.py verify` (8 of 8 passed), after a full stop and restart:

- HTTPS health, the web app, the shared client, the API (unauthenticated request refused with 401), and the absence of private and repository files
- Database mode `pilot` and the identity administrator row in state `pending`
- Headless Edge loaded the sign-in page over HTTPS with the trusted pilot certificate

Not yet verified, because they need the phone or your password: the phone's trust of the CA, the phone reaching the origin, the enrollment and activation, and sign-in with an authenticator code.
