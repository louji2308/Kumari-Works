"""Run real Chromium journeys through an isolated HTTPS pilot edge."""

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import secrets
import ssl
import subprocess
import sys
from threading import Thread
from urllib.error import HTTPError
from urllib.request import Request, urlopen

from playwright.sync_api import expect, sync_playwright

from identity import code, previous_code, step

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "tools"))
from dev import public_file

ORIGIN = "https://127.0.0.1:18443"
ADMIN = ORIGIN + "/admin.html"


def start_api(exe, env):
    from time import sleep

    process = subprocess.Popen([exe, "api"], env=env)
    for _ in range(80):
        if process.poll() is not None:
            break
        try:
            with urlopen(env["KW_URL"] + "/healthz", timeout=0.5) as response:
                if response.read() == b"ok":
                    return process
        except OSError:
            sleep(0.1)
    process.terminate()
    process.wait(timeout=12)
    raise RuntimeError("Pilot API failed to start")


def stop_api(process):
    if process.poll() is None:
        process.terminate()
    process.wait(timeout=12)


def proxy(api):
    class PilotEdge(BaseHTTPRequestHandler):
        def route(self):
            if self.path.startswith("/api/v1/"):
                headers = {key: value for key, value in self.headers.items()
                           if key.lower() in {"authorization", "content-type", "if-match", "idempotency-key", "origin"}}
                length = int(self.headers.get("Content-Length", "0"))
                data = self.rfile.read(length) if length else None
                req = Request(api + self.path, data, headers, method=self.command)
                try:
                    response = urlopen(req, timeout=20)
                except HTTPError as error:
                    response = error
                with response:
                    body = response.read()
                    self.send_response(response.status)
                    for key in ("Content-Type", "Referrer-Policy", "Cache-Control"):
                        if response.headers.get(key):
                            self.send_header(key, response.headers[key])
            else:
                resource = public_file(self.path)
                if resource is None:
                    self.send_error(404)
                    return
                body = resource.read_bytes()
                self.send_response(200)
                types = {".html": "text/html", ".css": "text/css", ".js": "text/javascript",
                         ".mjs": "text/javascript", ".png": "image/png", ".webp": "image/webp"}
                self.send_header("Content-Type", types[resource.suffix])
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        do_GET = do_POST = route

        def log_message(self, *_):
            pass

    return PilotEdge


def enroll(page, invitation, password, origin=None):
    target = origin or ORIGIN
    page.goto(target)
    expect(page.locator("#liveOrigin")).to_have_count(0)
    expect(page.locator("#useToken")).to_have_count(0)
    page.get_by_role("button", name="Set up account").click()
    page.get_by_label("Invitation code").fill(invitation)
    page.get_by_role("button", name="Continue").click()
    image = page.locator("[data-enroll-qr]")
    expect(image).to_be_visible()
    page.wait_for_function("document.querySelector('[data-enroll-qr]').naturalWidth === 256")
    assert image.get_attribute("src").startswith("blob:")
    key = page.locator("[data-enroll-key]").text_content()
    page.get_by_label("New password").fill(password)
    page.get_by_label("Authenticator code").fill(previous_code(key))
    page.get_by_role("button", name="Activate account").click()
    expect(page.locator("#login")).to_be_visible()
    expect(image).to_have_count(0)
    assert page.url.rstrip("/") == target
    return key


def open_menu(page):
    """Officer pages keep sign out and refresh in the menu sheet; admin pages have them in the desktop header."""
    menu = page.locator("#menuOpen")
    expect(menu).to_be_visible(timeout=20000)
    expect(page.locator("#page")).not_to_have_attribute("aria-busy", "true")
    menu.click()
    expect(page.locator("#menuSheet")).to_have_attribute("open", "")


def login(page, username, password, key):
    page.locator("#liveUser").fill(username)
    page.locator("#livePass").fill(password)
    page.locator("#liveCode").fill(code(key, step()))
    page.locator("#login button[type=submit]").click()


def open_action(account, label):
    details = account.locator("details").filter(has=account.page.locator("summary", has_text=label))
    details.locator("summary").click()
    return details


def mutate(account, title):
    details = open_action(account, title)
    details.get_by_label("Reason").fill("Approved pilot identity test")
    details.get_by_role("button", name=title).click()


def invite(account, title):
    mutate(account, title)
    output = account.locator("[data-private-invitation]")
    expect(output).to_be_visible()
    return output.locator("code").text_content()


def run(exe, env, tmp):
    assert json.loads(subprocess.check_output([exe, "init"], env=env)) == {}
    assert subprocess.run([exe, "rotate", "pd"], env=env, capture_output=True).returncode != 0
    assert subprocess.run([exe, "enroll", "pd", "pilot.test"], env=env, capture_output=True).returncode != 0
    for changes in ({"KW_ORIGIN": "http://127.0.0.1"}, {"KW_ORIGIN": ORIGIN + "/"}, {"KW_SECRET_KEY": ""}):
        assert subprocess.run([exe, "init"], env={**env, **changes}, capture_output=True).returncode != 0
    admin_user, officer_user = "pilot.test-admin", "pilot.test-officer"
    admin_invite = json.loads(subprocess.check_output([exe, "bootstrap-admin", admin_user], env=env))["invitation"]
    admin_password, first_password, new_password = (secrets.token_urlsafe(24) for _ in range(3))
    cert, key = Path(tmp) / "pilot-cert.pem", Path(tmp) / "pilot-server.key"
    subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
                    "-subj", "/CN=localhost", "-addext", "subjectAltName=IP:127.0.0.1",
                    "-out", str(cert), "-keyout", str(key)], check=True, capture_output=True)
    tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    tls.load_cert_chain(cert, key)
    api = start_api(exe, env)
    try:
        try:
            urlopen(Request(env["KW_URL"] + "/api/v1/auth/login", b"{}", {
                "Origin": "https://untrusted.invalid", "Content-Type": "application/json"
            }), timeout=5)
            raise AssertionError("Untrusted browser origin was accepted")
        except HTTPError as error:
            assert error.code == 403
        with ThreadingHTTPServer(("127.0.0.1", 18443), proxy(env["KW_URL"])) as edge, sync_playwright() as playwright:
            edge.socket = tls.wrap_socket(edge.socket, server_side=True)
            Thread(target=edge.serve_forever, daemon=True).start()
            browser = playwright.chromium.launch(executable_path=env["KW_BROWSER"])
            try:
                # Trust the test-only certificate in this browser. Production needs a trusted certificate.
                admin = browser.new_context(ignore_https_errors=True).new_page()
                officer = browser.new_context(ignore_https_errors=True, viewport={"width": 390, "height": 844},
                                               is_mobile=True, has_touch=True).new_page()
                admin_key = enroll(admin, admin_invite, admin_password, ADMIN)
                login(admin, admin_user, admin_password, admin_key)
                expect(admin.get_by_role("heading", name="Officer accounts")).to_be_visible()
                expect(admin.get_by_role("link", name="Payments")).to_have_count(0)
                admin.get_by_text("Create officer account", exact=True).click()
                admin.get_by_label("Username").fill(officer_user)
                admin.get_by_label("Display name").fill("Pilot Test Officer")
                admin.locator('select[name="role"]').select_option("ae")
                admin.get_by_label("District-wide access").check()
                admin.get_by_role("button", name="Create account", exact=True).click()
                account = admin.locator("[data-officer]").filter(has_text=officer_user)
                expect(account).to_contain_text("Pending setup")
                account.locator(":scope > summary").click()
                first_invite = invite(account, "Issue enrollment invitation")
                officer_key = enroll(officer, first_invite, first_password)
                login(officer, officer_user, first_password, officer_key)
                open_menu(officer)
                expect(officer.get_by_role("button", name="Sign out")).to_be_visible()
                officer.keyboard.press("Escape")
                expect(officer.get_by_role("link", name="Officer accounts")).to_have_count(0)
                assert officer.evaluate("document.documentElement.scrollWidth === innerWidth")
                admin.locator("#reload").click()
                expect(account).to_contain_text("Active")

                # Credentials, roles and live sessions survive an API restart.
                stop_api(api)
                api = start_api(exe, env)
                open_menu(officer)
                officer.locator("#reload").click()
                open_menu(officer)
                expect(officer.get_by_role("button", name="Sign out")).to_be_visible()
                officer.keyboard.press("Escape")
                expect(officer.locator("#page")).not_to_have_attribute("aria-busy", "true")
                expect(officer.locator("#warning")).to_be_hidden()
                account.locator(":scope > summary").click()
                recovery_invite = invite(account, "Issue recovery invitation")
                open_menu(officer)
                officer.locator("#reload").click()
                expect(officer.locator("#login")).to_be_visible()
                second_key = enroll(officer, recovery_invite, new_password)
                assert second_key != officer_key
                login(officer, officer_user, new_password, second_key)
                open_menu(officer)
                expect(officer.get_by_role("button", name="Sign out")).to_be_visible()
                officer.keyboard.press("Escape")
                admin.locator("#reload").click()
                expect(account).to_contain_text("Active")
                account.locator(":scope > summary").click()
                mutate(account, "Suspend account")
                expect(account).to_contain_text("Suspended")
                open_menu(officer)
                officer.locator("#reload").click()
                expect(officer.locator("#login")).to_be_visible()
                admin.reload()
                expect(admin.locator("#login")).to_be_visible()
                print("PASS HTTPS pilot browser, administrator provisioning, mobile QR, persistence, recovery and suspension")
            finally:
                browser.close()
                edge.shutdown()
    finally:
        stop_api(api)
