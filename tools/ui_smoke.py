"""Browser smoke test for the connected read-only view (docs/NEXT.md milestone 1).

Usage (after the launcher is running with `python tools/dev.py web`):
    set KW_TEST_USER=<test username>            (enrolled with `kw enroll` on a disposable database)
    set KW_TEST_PASSWORD=<test password>
    set KW_TEST_TOTP_SECRET=<base32 secret from the enrolment URI>
    python tools/ui_smoke.py --api http://127.0.0.1:8080 --browser "C:/Program Files/Google/Chrome/Application/chrome.exe"
    python tools/ui_smoke.py --width 375 --height 812 ...      (phone width, full-screen layout)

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
import sys
import time
from playwright.sync_api import sync_playwright

APP = 'http://localhost:5173/'


def fail(msg):
    print('FAIL', msg)
    sys.exit(1)


def check(cond, msg):
    if not cond:
        fail(msg)
    print('PASS', msg)


def totp_now(secret_b32):
    key = base64.b32decode(secret_b32 + '=' * (-len(secret_b32) % 8))
    mac = hmac.new(key, struct.pack('>Q', int(time.time()) // 30), hashlib.sha1).digest()
    o = mac[-1] & 0x0f
    return '%06d' % ((struct.unpack('>I', mac[o:o + 4])[0] & 0x7fffffff) % 1000000)


def connect(page, api, user, password, code):
    page.locator('[data-do="menu"]').click()
    page.locator('[data-do="live"]').click()
    page.wait_for_selector('#liveUser')
    page.fill('#liveOrigin', api)
    page.fill('#liveUser', user)
    page.fill('#livePass', password)
    page.fill('#liveCode', code)
    page.locator('[data-do="commit"]').click()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--api', default='http://127.0.0.1:8080')
    ap.add_argument('--browser', required=True)
    ap.add_argument('--offline-expected', action='store_true')
    ap.add_argument('--provisional-expected', action='store_true',
                    help='Run after the register is degraded (a failed sync): checks the provisional labels')
    ap.add_argument('--width', type=int, default=1280)
    ap.add_argument('--height', type=int, default=800)
    args = ap.parse_args()
    user = os.environ.get('KW_TEST_USER', '')
    password = os.environ.get('KW_TEST_PASSWORD', '')
    totp_secret = os.environ.get('KW_TEST_TOTP_SECRET', '')
    if not (user and password and totp_secret):
        sys.exit('Set KW_TEST_USER, KW_TEST_PASSWORD and KW_TEST_TOTP_SECRET for an enrolled test identity.')

    with sync_playwright() as p:
        browser = p.chromium.launch(executable_path=args.browser)
        ctx = browser.new_context(viewport={'width': args.width, 'height': args.height})
        page = ctx.new_page()
        errors = []
        page.on('pageerror', lambda e: errors.append(str(e)))
        session = {}

        def grab(resp):
            if resp.url.endswith('/api/v1/auth/login') and resp.status == 200:
                session['token'] = resp.json()['token']
        page.on('response', grab)
        page.goto(APP)
        page.wait_for_selector('#page')
        check('Pending bill value' in page.inner_text('#page'), 'demo home renders without the API')

        if args.offline_expected:
            connect(page, args.api, user, password, totp_now(totp_secret))
            page.wait_for_selector('#warning', timeout=15000)
            check('cannot be reached' in page.inner_text('#overlay'),
                  'disconnected API shows a visible failure, not demo totals')
            browser.close()
            return

        if args.provisional_expected:
            connect(page, args.api, user, password, totp_now(totp_secret))
            page.wait_for_function("document.querySelector('#page') && document.querySelector('#page').innerText.includes('Read only')", timeout=15000)
            text = page.inner_text('#page')
            check('The source feed is unavailable' in text and 'Provisional value' in text and 'Not confirmed' in text,
                  'degraded register shows provisional values as not confirmed')
            page.locator('[data-do^="liveWork:"]', has_text='KW-001').first.click()
            page.wait_for_function("document.querySelector('#page') && document.querySelector('#page').innerText.includes('Provisional, not confirmed')", timeout=15000)
            detail = page.inner_text('#page')
            check('Not confirmed' in detail and 'Potential gross' not in detail, 'KW-001 is labelled provisional, not potential gross')
            browser.close()
            return

        # Wrong password: visible failure inside the sheet, no session.
        connect(page, args.api, user, 'wrong-password-value', totp_now(totp_secret))
        page.wait_for_selector('#warning', timeout=15000)
        check('Sign-in failed' in page.inner_text('#overlay'), 'wrong password is rejected visibly')
        check('token' not in session, 'no session is issued for a wrong password')

        # Correct credentials: connected summary from the API.
        page.fill('#liveOrigin', args.api)
        page.fill('#liveUser', user)
        page.fill('#livePass', password)
        page.fill('#liveCode', totp_now(totp_secret))
        page.locator('[data-do="commit"]').click()
        page.wait_for_function("document.querySelector('#page') && document.querySelector('#page').innerText.includes('Read only')", timeout=15000)
        text = page.inner_text('#page')
        check('Eligible unbilled' in text and '₹3,75,000' in text, 'summary shows 1 unbilled case worth ₹3,75,000 from the API')
        cards = page.locator('[data-do^="liveWork:"]').count()
        check(cards == 8, f'register lists the 8 API works (found {cards})')

        # Source-backed detail for KW-001.
        page.locator('[data-do^="liveWork:"]', has_text='KW-001').first.click()
        page.wait_for_function("document.querySelector('#page') && document.querySelector('#page').innerText.includes('Potential gross')", timeout=15000)
        detail = page.inner_text('#page')
        check('eligible_unbilled' in detail and '₹3,75,000' in detail, 'KW-001 eligibility shows potential gross ₹3,75,000')
        check('300' in detail and '800' in detail and '500' in detail, 'KW-001 quantities 800 verified, 500 billed, 300 free are shown')
        overflow = page.evaluate("() => { const p = document.querySelector('#page'); return [p.scrollWidth - p.clientWidth, document.documentElement.scrollWidth - innerWidth]; }")
        check(overflow[0] <= 1 and overflow[1] <= 1, f'no horizontal overflow at {args.width}px wide (overflow {overflow})')

        # The session token and the password must never reach storage or the page source.
        token = session.get('token', '')
        stored = page.evaluate('() => JSON.stringify(Object.entries(localStorage))')
        check(bool(token) and token not in stored and token not in page.content(), 'session token is not in storage or page HTML')
        check(password not in stored and password not in page.content(), 'password is not in storage or page HTML')

        # Tamil labels on the connected screen.
        page.evaluate("() => { data.locale = 'ta'; go('live', {}, true); }")
        check('இணைக்கப்பட்ட' in page.inner_text('#page'), 'connected screens have Tamil labels when Tamil is selected')
        page.evaluate("() => { data.locale = 'en'; persist(); go('live', {}, true); }")

        # An expired session is detected before any request. The page drops the token and asks for sign-in again.
        page.evaluate("async () => { const kw = await liveKw(); await kw.request('session/logout', {body: {confirm: true}, key: crypto.randomUUID()}); live.expiresAt = '2000-01-01T00:00:00Z'; }")
        page.locator('[data-do="liveRefresh"]').click()
        page.wait_for_function("document.querySelector('#page') && document.querySelector('#page').innerText.includes('Sign in again')", timeout=15000)
        check(page.evaluate("() => live.token === ''"), 'expired session asks for sign-in again and drops the token')

        # Disconnect returns to demo records only.
        page.evaluate("() => liveDisconnect()")  # the session was already ended above
        page.wait_for_function("document.querySelector('#page').innerText.includes('Pending bill value')", timeout=15000)
        check(True, 'disconnect returns to demo records')

        check(not errors, 'no uncaught page errors (' + '; '.join(errors[:3]) + ')')
        browser.close()


if __name__ == '__main__':
    main()
