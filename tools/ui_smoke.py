"""Browser smoke test for the connected read-only view (docs/NEXT.md milestone 1).

Usage (after the launcher is running with `python tools/dev.py web`):
    set KW_TEST_TOKEN=<test token for identity pd, from a disposable local test database>
    python tools/ui_smoke.py --api http://127.0.0.1:8080 --browser "C:/Program Files/Google/Chrome/Application/chrome.exe"

Needs the Python package playwright. The token is read from the environment and is never printed or saved.
Mode `--offline-expected` only checks the visible failure when the API is stopped.
"""
import argparse
import os
import sys
from playwright.sync_api import sync_playwright

APP = 'http://localhost:5173/'


def fail(msg):
    print('FAIL', msg)
    sys.exit(1)


def check(cond, msg):
    if not cond:
        fail(msg)
    print('PASS', msg)


def connect(page, api, token, expect_error=None):
    page.locator('[data-do="menu"]').click()
    page.locator('[data-do="live"]').click()
    page.wait_for_selector('#liveToken')
    page.fill('#liveOrigin', api)
    page.fill('#liveToken', token)
    page.locator('[data-do="commit"]').click()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--api', default='http://127.0.0.1:8080')
    ap.add_argument('--browser', required=True)
    ap.add_argument('--offline-expected', action='store_true')
    args = ap.parse_args()
    token = os.environ.get('KW_TEST_TOKEN', '')
    if not token:
        sys.exit('Set KW_TEST_TOKEN to a test token for identity pd.')

    with sync_playwright() as p:
        browser = p.chromium.launch(executable_path=args.browser)
        ctx = browser.new_context(viewport={'width': 1280, 'height': 800})
        page = ctx.new_page()
        errors = []
        page.on('pageerror', lambda e: errors.append(str(e)))
        page.goto(APP)
        page.wait_for_selector('#page')
        check('Pending bill value' in page.inner_text('#page'), 'demo home renders without the API')

        if args.offline_expected:
            connect(page, args.api, token)
            page.wait_for_selector('#warning', timeout=15000)
            check('cannot be reached' in page.inner_text('#overlay'),
                  'disconnected API shows a visible failure, not demo totals')
            browser.close()
            return

        # Wrong token: visible, specific failure inside the sheet.
        connect(page, args.api, 'not-a-real-token')
        page.wait_for_selector('#warning', timeout=15000)
        check('expired or the token was rejected' in page.inner_text('#overlay'), 'wrong token is rejected visibly')

        # Correct token: connected summary from the API.
        page.fill('#liveOrigin', args.api)
        page.fill('#liveToken', token)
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

        # Token must never reach storage or the page source.
        stored = page.evaluate('() => JSON.stringify(Object.entries(localStorage))')
        check(token not in stored and token not in page.content(), 'test token is not in storage or page HTML')

        # Tamil labels on the connected screen.
        page.evaluate("() => { data.locale = 'ta'; go('live', {}, true); }")
        check('இணைக்கப்பட்ட' in page.inner_text('#page'), 'connected screens have Tamil labels when Tamil is selected')
        page.evaluate("() => { data.locale = 'en'; persist(); go('live', {}, true); }")

        # Disconnect returns to demo records only.
        page.evaluate("() => liveDisconnect()")
        page.wait_for_function("document.querySelector('#page').innerText.includes('Pending bill value')", timeout=15000)
        check(True, 'disconnect returns to demo records')

        check(not errors, 'no uncaught page errors (' + '; '.join(errors[:3]) + ')')
        browser.close()


if __name__ == '__main__':
    main()
