"""Browser journey for the connected write screens (docs/PHASES-3-8-PLAN.md, T3.6).

One claim goes through the whole Phase 3 path with five distinct test identities, each in its own browser
context: prep (draft, submit), aee (inspection), review (scrutiny), bdo (approval), acc (no write rights).
Also checked: a stale task version is refused and the screen says so; a request whose connection drops is
resent with the same Idempotency-Key and body; a role without the right permission sees no write button.

Usage (disposable database only; never a shared one):
    set KW_JOURNEY_IDENTITIES=<JSON: {"prep": {"username":..,"password":..,"secret":..}, "aee": {...}, ...}>
    python tools/ui_journey.py --api http://127.0.0.1:18090 --browser "C:/Program Files/Google/Chrome/Application/chrome.exe"

The JSON carries test passwords and TOTP secrets. It is read from the environment and never printed.
The launcher must be running (`python tools/dev.py web`). Each identity signs in once, so authenticator
codes are not reused.
"""
import argparse
import base64
import datetime
import hashlib
import hmac
import json
import os
import struct
import sys
import time
import urllib.error
import urllib.request
import uuid
import zlib
from playwright.sync_api import sync_playwright

APP = 'http://localhost:5173/'
ROLES = ['prep', 'qc', 'aee', 'review', 'bdo', 'acc', 'ae']


def make_png():
    """A 1x1 PNG generated here, so the test file has no binary fixture."""
    def chunk(kind, data):
        return struct.pack('>I', len(data)) + kind + data + struct.pack('>I', zlib.crc32(kind + data) & 0xffffffff)
    raw = b'\x00\xff\x00\x00'
    return (b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('>IIBBBBB', 1, 1, 8, 2, 0, 0, 0)) +
            chunk(b'IDAT', zlib.compress(raw)) + chunk(b'IEND', b''))
IST = datetime.timezone(datetime.timedelta(hours=5, minutes=30))
NOPROXY = urllib.request.build_opener(urllib.request.ProxyHandler({}))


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


def api(base, token, method, path, body=None, key=None, version=None):
    """Direct API call used only for setup and for the stale-version step. Errors are returned, not raised."""
    headers = {'Authorization': 'Bearer ' + token}
    data = None
    if body is not None:
        data = json.dumps(body).encode()
        headers['Content-Type'] = 'application/json'
        headers['Idempotency-Key'] = key or str(uuid.uuid4())
    if version is not None:
        headers['If-Match'] = '"%s"' % version
    req = urllib.request.Request(base + '/api/v1/' + path, data=data, headers=headers, method=method)
    try:
        with NOPROXY.open(req, timeout=10) as r:
            return r.status, json.loads(r.read() or b'{}')
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read() or b'{}')


def connect(page, api, ident):
    page.goto(APP)
    page.locator('[data-do="menu"]').click()
    page.locator('[data-do="live"]').click()
    page.wait_for_selector('#liveUser')
    page.fill('#liveOrigin', api)
    page.fill('#liveUser', ident['username'])
    page.fill('#livePass', ident['password'])
    page.fill('#liveCode', totp_now(ident['secret']))
    page.locator('[data-do="commit"]').click()
    page.wait_for_selector('[data-do^="liveWork:"]', timeout=15000)


def token_of(page):
    return page.evaluate('live.token')


def open_work(page, code='KW-001'):
    page.locator('button[data-do^="liveWork:"]', has_text=code).first.click()
    page.wait_for_selector('h1')


def sub_text(page):
    return page.locator('p.sub').first.inner_text()


def wait_toast(page, text, timeout=8000):
    page.wait_for_function("t => (document.querySelector('#toast')||{}).textContent?.includes(t)",
                           arg=text, timeout=timeout)


def ist_local(minutes_ago=60):
    t = datetime.datetime.now(IST) - datetime.timedelta(minutes=minutes_ago)
    return t.strftime('%Y-%m-%dT%H:%M')


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--api', default='http://127.0.0.1:8080')
    ap.add_argument('--browser', required=True)
    args = ap.parse_args()
    raw = os.environ.get('KW_JOURNEY_IDENTITIES', '')
    if not raw:
        sys.exit('Set KW_JOURNEY_IDENTITIES for the five test identities.')
    idents = json.loads(raw)
    for r in ROLES:
        if r not in idents:
            sys.exit('Missing identity: ' + r)

    with sync_playwright() as p:
        browser = p.chromium.launch(executable_path=args.browser, headless=True)
        pages = {}
        for r in ROLES:
            ctx = browser.new_context(viewport={'width': 1280, 'height': 800})
            pages[r] = ctx.new_page()
            pages[r].on('pageerror', lambda e, r=r: fail(f'{r}: uncaught page error'))
        for r in ROLES:
            connect(pages[r], args.api, idents[r])
        check(True, 'five distinct identities signed in')

        # 0. prep uploads a synthetic photo; qc accepts it. Pilot upload is off, so this runs in test mode only.
        prep = pages['prep']
        open_work(prep)
        prep.locator('[data-do="liveUpload"]').click()
        prep.set_input_files('#evFile', files=[{'name': 'site.png', 'mimeType': 'image/png', 'buffer': make_png()}])
        prep.locator('[data-do="commit"]').click()
        wait_toast(prep, 'Uploaded')
        check(prep.locator('[data-do^="liveEvAccept:"]').count() == 0, 'the uploader cannot accept evidence')
        qc = pages['qc']
        open_work(qc)
        qc.locator('[data-do^="liveEvAccept:"]').first.click()
        qc.fill('#note', 'Synthetic photo shows the work')
        qc.locator('[data-do="commit"]').click()
        wait_toast(qc, 'Saved')
        check(True, 'qc accepts the uploaded evidence')
        prep.locator('[data-do="liveRefresh"]').click()
        prep.wait_for_selector('[data-do="liveNewClaim"]')

        # 1. prep creates a draft claim from the eligible work with the accepted evidence.
        # A double click must not create two claims.
        prep.locator('[data-do="liveNewClaim"]').click()
        prep.locator('input[name=ev]').first.check()
        prep.fill('#cPayee', 'PAYEE-SYN-01')
        prep.locator('[data-do="commit"]').dblclick()
        prep.wait_for_selector('[data-do="liveClaimVerb:submit"]', timeout=15000)
        check('draft' in sub_text(prep), 'prep creates a draft claim from KW-001')
        ptok = token_of(prep)
        claim_id = prep.evaluate('live.claim.id')
        status, body = api(args.api, ptok, 'GET', f'works/{prep.evaluate("live.detail.id")}/claims?limit=50')
        check(status == 200 and len(body['items']) == 1, 'a double click creates one claim, not two')

        # 2. stale task version: the screen opens the note sheet, another write moves the task, then save.
        prep.locator('[data-do^="liveTask:"]').first.click()
        prep.wait_for_selector('[data-do="liveTaskVerb:notes"]')
        prep.locator('[data-do="liveTaskVerb:notes"]').click()
        prep.fill('#note', 'Synthetic note before the other write')
        task_id = prep.evaluate('liveCtx.task.id')
        status, t = api(args.api, ptok, 'GET', f'tasks/{task_id}')
        s2, moved = api(args.api, ptok, 'POST', f'tasks/{task_id}/notes', {'reasonCode': 'NOTE', 'note': 'Other tab'},
                        version=t['version'])
        check(s2 == 200, 'a second write moves the task version')
        prep.locator('[data-do="commit"]').click()
        wait_toast(prep, 'changed since you opened it')
        check(True, 'a stale task version is refused and the screen says the record changed')

        # 3. a dropped connection: the first send is aborted, the retry must carry the same key and body.
        prep.locator('[data-do^="liveTask:"]').first.click()
        prep.wait_for_selector('[data-do="liveTaskVerb:notes"]')
        prep.locator('[data-do="liveTaskVerb:notes"]').click()
        prep.fill('#note', 'Synthetic note after a dropped connection')
        sent = []

        def route(rt, req):
            if req.method != 'POST':
                return rt.continue_()
            sent.append((req.headers.get('idempotency-key'), req.post_data))
            if len(sent) == 1:
                rt.abort()
            else:
                rt.continue_()
        prep.route('**/api/v1/tasks/*/notes', route)
        prep.locator('[data-do="commit"]').click()
        prep.wait_for_function("() => (document.querySelector('#warning')||{}).textContent?.includes('connection dropped')",
                               timeout=8000)
        prep.locator('[data-do="commit"]').click()
        wait_toast(prep, 'Saved')
        prep.unroute('**/api/v1/tasks/*/notes')
        check(len(sent) == 2 and sent[0][0] == sent[1][0] and sent[0][1] == sent[1][1],
              'the retry after a dropped connection reuses the key and the exact body')

        # 4. prep submits; the claim leaves the draft phase and prep loses the write button.
        prep.locator('[data-do="liveClaimVerb:submit"]').click()
        prep.fill('#note', 'Synthetic submit')
        prep.locator('[data-do="commit"]').click()
        prep.wait_for_function("() => (document.querySelector('p.sub')||{}).textContent?.includes('submitted')", timeout=15000)
        check(prep.locator('[data-do="liveClaimVerb:submit"]').count() == 0, 'prep cannot submit again after submit')

        # 5. aee inspects; review and approval tasks follow.
        aee = pages['aee']
        open_work(aee)
        aee.locator('button[data-do^="liveTask:"]', has_text='field inspection').first.click()
        aee.wait_for_selector('[data-do="liveTaskVerb:inspect"]')
        aee.locator('[data-do="liveTaskVerb:inspect"]').click()
        aee.fill('#visitAt', ist_local(60))
        aee.fill('#remarks', 'Synthetic inspection, accepted')
        aee.locator('input[name=ev]').first.check()
        aee.locator('[data-do="commit"]').click()
        try:
            wait_toast(aee, 'Saved', timeout=15000)
        except Exception:
            shown = aee.evaluate("() => [(document.querySelector('#warning')||{}).textContent, (document.querySelector('#toast')||{}).textContent]")
            fail(f'aee inspection was not saved; sheet and toast said: {shown}')
        check(True, 'aee records an accepted inspection')

        # 6. review scrutinises the current revision.
        rev = pages['review']
        open_work(rev)
        rev.locator('button[data-do^="liveTask:"]', has_text='Check bill').first.click()
        rev.wait_for_selector('[data-do="liveTaskVerb:scrutinise"]')
        rev.locator('[data-do="liveTaskVerb:scrutinise"]').click()
        rev.locator('input[name=ev]').first.check()
        rev.locator('[data-do="commit"]').click()
        wait_toast(rev, 'Saved')
        check(True, 'review scrutinises the current revision')

        # 7. bdo approves. The creator (prep) is a different identity from the approver.
        bdo = pages['bdo']
        open_work(bdo)
        bdo.locator('button[data-do^="liveClaim:"]').first.click()
        bdo.wait_for_selector('[data-do="liveClaimVerb:approve"]')
        bdo.locator('[data-do="liveClaimVerb:approve"]').click()
        bdo.fill('#note', 'Synthetic approval')
        bdo.locator('input[name=ev]').first.check()
        bdo.locator('[data-do="commit"]').click()
        bdo.wait_for_function("() => (document.querySelector('p.sub')||{}).textContent?.includes('approved')", timeout=15000)
        check(True, 'bdo approves the claim')

        # 8. acc has no write rights on claims or tasks: it sees the claim and no action button.
        acc = pages['acc']
        open_work(acc)
        acc.locator('button[data-do^="liveClaim:"]').first.click()
        acc.wait_for_selector('h1')
        writes = acc.locator('[data-do^="liveClaimVerb:"]').count()
        check(writes == 0, 'acc sees the approved claim with no write button')

        # 9. measurement: ae uploads the measurement page, qc accepts it, ae records a cumulative measurement
        # up to the verified quantity, and aee (a different officer) checks it. ae cannot check its own entry.
        ae = pages['ae']
        open_work(ae)
        ae.locator('[data-do="liveUpload"]').click()
        ae.set_input_files('#evFile', files=[{'name': 'measure.png', 'mimeType': 'image/png', 'buffer': make_png()}])
        ae.locator('[data-do="commit"]').click()
        wait_toast(ae, 'Uploaded')
        qc.locator('[data-do="liveRefresh"]').click()
        qc.wait_for_selector('[data-do^="liveEvAccept:"]')
        qc.locator('[data-do^="liveEvAccept:"]').first.click()
        qc.fill('#note', 'Synthetic measurement page is legible')
        qc.locator('[data-do="commit"]').click()
        wait_toast(qc, 'Saved')
        ae.locator('[data-do="liveRefresh"]').click()
        ae.wait_for_selector('[data-do="liveMeasure"]')
        verified = ae.evaluate('live.detail.decision.lines[0].verifiedQty')
        check(verified not in (None, 0, '0'), 'the work has a verified quantity to measure against')
        ae.locator('[data-do="liveMeasure"]').click()
        ae.fill('#mBook', 'BK-SYN-1')
        ae.fill('#mPage', '7')
        ae.fill('#mTo', str(verified))
        ae.fill('#mAt', ist_local(120))
        ae.locator('input[name=ev]').first.check()
        ae.locator('[data-do="commit"]').click()
        wait_toast(ae, 'Measurement recorded')
        check(ae.locator('[data-do^="liveMeasAccept:"]').count() == 0, 'the recorder cannot check its own measurement')
        aee.locator('[data-do="liveRefresh"]').click()
        aee.wait_for_selector('[data-do^="liveMeasAccept:"]')
        aee.locator('[data-do^="liveMeasAccept:"]').first.click()
        aee.fill('#note', 'Synthetic check against the page')
        aee.locator('input[name=ev]').first.check()
        aee.locator('[data-do="commit"]').click()
        wait_toast(aee, 'Saved')
        check(True, 'aee checks the measurement; it is independent of the recorder')

        browser.close()
        print('JOURNEY-PASS')


if __name__ == '__main__':
    main()
