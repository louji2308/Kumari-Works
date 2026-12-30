"""Check the signed-in web interface against an isolated, freshly seeded API.

Usage (after the launcher is running with `python tools/dev.py web`):
    set KW_TEST_USER=<test username>            (enrolled with `kw enroll` on a disposable database)
    set KW_TEST_PASSWORD=<test password>
    set KW_TEST_TOTP_SECRET=<base32 secret from the enrollment output>
    python tools/ui_smoke.py --api http://127.0.0.1:8080 --browser "C:/Program Files/Google/Chrome/Application/chrome.exe"
    python tools/ui_smoke.py --width 375 --height 812 ...      (phone width, full-screen layout)
    python tools/ui_smoke.py --provisional-expected ...        (after a degraded sync)

Needs the Python package playwright. Credentials come from the environment and are never printed or saved.
Mode `--offline-expected` only checks the visible failure when the API is stopped.
A run signs in once, so two runs need a new authenticator code. Wait for the next 30-second window between runs.
"""
import argparse
import base64
import hashlib
import hmac
import os
import struct
import time

from playwright.sync_api import expect, sync_playwright

APP = 'http://localhost:5173/'


def totp_now(secret_b32):
    secret = base64.b32decode(secret_b32 + '=' * (-len(secret_b32) % 8))
    mac = hmac.new(secret, struct.pack('>Q', int(time.time()) // 30), hashlib.sha1).digest()
    offset = mac[-1] & 0x0F
    value = struct.unpack_from('>I', mac, offset)[0] & 0x7FFFFFFF
    return f'{value % 1000000:06d}'


def submit(page, api, user, password, code):
    page.locator('#liveOrigin').fill(api)
    page.locator('#liveUser').fill(user)
    page.locator('#livePass').fill(password)
    page.locator('#liveCode').fill(code)
    page.locator('#login button[type=submit]').click()


def check_heatmap_grid(heatmap):
    grid = heatmap.locator('#matrix')
    expect(grid.locator('table')).to_be_visible()
    assert grid.evaluate('grid => grid.scrollWidth === grid.clientWidth')
    assert grid.locator('.heat').evaluate_all('cells => cells.every(cell => cell.textContent.trim() === "")')


def run(browser, api, user, password, secret, offline=False, provisional=False, width=1280, height=800):
    page = browser.new_page(viewport={'width': width, 'height': height})
    errors = []
    tokens = []
    page.on('pageerror', lambda err: errors.append(err.name))

    def capture_token(response):
        if response.url.endswith('/auth/login') and response.request.method == 'POST' and response.ok:
            try:
                body = response.json()
            except Exception:
                return
            if isinstance(body, dict) and body.get('token'):
                tokens.append(body['token'])

    page.on('response', capture_token)
    try:
        page.goto(APP)
        expect(page.locator('#heatmap')).to_have_count(0)
        if offline:
            submit(page, api, user, password, totp_now(secret))
            expect(page.locator('#warning')).to_contain_text('API cannot be reached')
            expect(page.locator('#heatmap')).to_have_count(0)
            assert not errors, errors
            print('PASS offline sign-in shows a connection error')
            return

        if provisional:
            submit(page, api, user, password, totp_now(secret))
            expect(page.locator('#heatmap')).to_be_visible()
            expect(page.locator('#page')).to_contain_text('Provisional')
            expect(page.locator('#page')).to_contain_text('Degraded')
            page.locator('.work-row', has_text='KW-001').first.click()
            expect(page.locator('#page')).to_contain_text('Provisional value only')
            assert page.evaluate('document.documentElement.scrollWidth <= window.innerWidth')
            assert not errors, errors
            print('PASS degraded register shows provisional labels')
            return

        submit(page, api, user, 'invalid-test-password', totp_now(secret))
        expect(page.locator('#warning')).to_contain_text('Sign-in failed')
        expect(page.locator('#heatmap')).to_have_count(0)
        assert not tokens, 'no session should be issued for a wrong password'
        submit(page, api, user, password, totp_now(secret))
        heatmap = page.locator('#heatmap')
        expect(heatmap).to_be_visible()
        expect(page.locator('.stat').filter(has_text='Eligible unbilled')).to_contain_text('₹3,75,000')
        expect(heatmap.get_by_role('button', name='All works · Built · 2/8')).to_be_visible()
        expect(heatmap.get_by_role('button', name='All works · Verified · 4/8')).to_be_visible()
        check_heatmap_grid(heatmap)
        heatmap.get_by_role('button', name='Scheme', exact=True).click()
        expect(heatmap.get_by_role('rowheader', name='PIPE')).to_be_visible()
        heatmap.get_by_role('button', name='Work', exact=True).click()
        cell = heatmap.get_by_role('button', name='KW-001 · Verified · 1/1')
        cell.focus()
        cell.press('Enter')
        expect(cell).to_have_attribute('aria-pressed', 'true')
        heatmap.get_by_role('link', name='KW-001 · Keeriparai pipeline').click()
        expect(page.locator('#page')).to_contain_text('Potential gross')
        for text in ('800 m', '500 m', '300 m', '₹3,75,000'):
            expect(page.locator('#page')).to_contain_text(text)
        assert page.evaluate('document.documentElement.scrollWidth <= window.innerWidth'), (
            f'horizontal overflow at {width}px wide')
        page.locator('#reload').click()
        expect(page.locator('#page')).to_contain_text('₹3,75,000')
        # The session token and password must never reach storage or page HTML.
        stored = page.evaluate('() => JSON.stringify(Object.entries(localStorage))')
        html = page.content()
        assert tokens and all(tok not in stored and tok not in html for tok in tokens), (
            'session token must not be in storage or page HTML')
        assert password not in stored and password not in html, (
            'password must not be in storage or page HTML')
        page.locator('#language').click()
        expect(page.locator('#page')).to_contain_text('பட்டியல் தகுதி')
        page.locator('nav a[href="#home"]').click()
        expect(heatmap.get_by_role('heading')).to_contain_text('நிலை வாரியான முன்னேற்றம்')
        for phone_width in (320, 375):
            page.set_viewport_size({'width': phone_width, 'height': 812})
            for mode in ('வட்டாரம்', 'திட்டம்', 'பணி'):
                heatmap.get_by_role('button', name=mode, exact=True).click()
                check_heatmap_grid(heatmap)
            assert page.evaluate('document.documentElement.scrollWidth === window.innerWidth')
        assert page.evaluate('Object.keys(localStorage).every(key => key === "kumari.language")')
        with page.expect_response(lambda response: response.url.endswith('/session/logout')
                                  and response.request.method == 'POST') as logout:
            page.locator('#logout').click()
        assert logout.value.ok, 'session revocation failed'
        expect(page.locator('#login')).to_be_visible()
        expect(heatmap).to_have_count(0)
        assert not errors, errors
        print('PASS password and authenticator sign-in, heatmap drill-down, work reload, keyboard, Tamil and phone layout')
    finally:
        page.close()


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--api', default='http://127.0.0.1:8080')
    parser.add_argument('--browser', required=True)
    parser.add_argument('--offline-expected', action='store_true')
    parser.add_argument('--provisional-expected', action='store_true',
                        help='Run after the register is degraded (a failed sync): checks the provisional labels')
    parser.add_argument('--width', type=int, default=1280)
    parser.add_argument('--height', type=int, default=800)
    args = parser.parse_args()
    try:
        credentials = [os.environ[key] for key in ('KW_TEST_USER', 'KW_TEST_PASSWORD', 'KW_TEST_TOTP_SECRET')]
    except KeyError as error:
        parser.error(f'Set {error.args[0]} for an enrolled synthetic test identity.')
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(executable_path=args.browser)
        try:
            run(browser, args.api, *credentials, offline=args.offline_expected,
                provisional=args.provisional_expected, width=args.width, height=args.height)
        finally:
            browser.close()
