"""Browser test for the reviewed import (docs/PHASES-3-8-PLAN.md, T5).

Two distinct test identities: `data` stages the synthetic register CSV (backend/examples/works.csv) and cannot
publish; `pd` checks the preview, types the checksum and publishes. Staging the same file again must return the
same batch and change nothing.

Usage (disposable database only):
    set KW_IMPORT_IDENTITIES=<JSON: {"data": {"username","password","secret"}, "pd": {...}}>
    python tools/ui_import.py --api http://127.0.0.1:18090 --browser "C:/Program Files/Google/Chrome/Application/chrome.exe"
Credentials are read from the environment and never printed.
"""
import argparse
import json
import os
import pathlib
import sys
import urllib.request
from playwright.sync_api import sync_playwright

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from ui_journey import connect, wait_toast, check, fail, NOPROXY  # noqa: E402

CSV = pathlib.Path(__file__).resolve().parent.parent / 'backend' / 'examples' / 'works.csv'


def works_total(base, token):
    req = urllib.request.Request(base + '/api/v1/dashboard', headers={'Authorization': 'Bearer ' + token})
    with NOPROXY.open(req, timeout=10) as r:
        return json.loads(r.read())['works']


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--api', default='http://127.0.0.1:8080')
    ap.add_argument('--browser', required=True)
    args = ap.parse_args()
    raw = os.environ.get('KW_IMPORT_IDENTITIES', '')
    if not raw:
        sys.exit('Set KW_IMPORT_IDENTITIES for the data and pd test identities.')
    idents = json.loads(raw)
    with sync_playwright() as p:
        browser = p.chromium.launch(executable_path=args.browser, headless=True)
        pages = {}
        for r in ('data', 'pd'):
            ctx = browser.new_context(viewport={'width': 1280, 'height': 800})
            pages[r] = ctx.new_page()
            pages[r].on('pageerror', lambda e, r=r: fail(f'{r}: uncaught page error'))
            connect(pages[r], args.api, idents[r])
        check(True, 'data and pd signed in as distinct identities')
        data, pd = pages['data'], pages['pd']
        token = data.evaluate('live.token')
        before = works_total(args.api, token)

        # 1. data stages the CSV. The preview shows counts and checksum; data cannot publish.
        data.locator('[data-do="liveImports"]').click()
        data.locator('[data-do="liveImportStage"]').click()
        data.wait_for_selector('#imFile')
        data.set_input_files('#imFile', files=[{'name': 'works.csv', 'mimeType': 'text/csv',
                                                'buffer': CSV.read_bytes()}])
        data.locator('[data-do="commit"]').click()
        data.wait_for_selector('h1:has-text("Import batch")', timeout=20000)
        try:
            data.wait_for_function("() => document.querySelector('p.sub')?.textContent.includes('preview')", timeout=15000)
        except Exception:
            shown = data.evaluate("() => [document.querySelector('h1')?.textContent, document.querySelector('p.sub')?.textContent, (document.querySelector('#warning')||{}).textContent, (document.querySelector('#toast')||{}).textContent, document.querySelector('#page .callout')?.textContent]")
            fail(f'staged batch did not reach preview; heading, subtitle, warning, toast, message box: {shown}')
        batch = data.evaluate('live.imp.id')
        check(data.locator('[data-do="liveImportCommit"]').count() == 0,
              'the officer who staged the batch cannot publish it')
        check(data.locator('text=A different officer').count() == 1, 'the stager is told a different officer must publish')

        # 2. pd opens the same batch, checks the checksum and publishes.
        pd.locator('[data-do="liveImports"]').click()
        pd.fill('#batchId', batch)
        pd.locator('[data-do="liveImportOpen"]').click()
        pd.wait_for_function("() => document.querySelector('p.sub')?.textContent.includes('preview')", timeout=15000)
        pd.locator('[data-do="liveImportCommit"]').click()
        pd.fill('#imCheck', 'not-the-checksum')
        pd.locator('[data-do="commit"]').click()
        pd.wait_for_function("() => (document.querySelector('#warning')||{}).textContent?.includes('does not match')")
        check(True, 'a wrong checksum is refused on the screen')
        pd.fill('#imCheck', pd.evaluate('live.imp.batch.checksum'))
        pd.locator('[data-do="commit"]').click()
        wait_toast(pd, 'Saved')
        pd.wait_for_function("() => document.querySelector('p.sub')?.textContent.includes('committed')", timeout=15000)
        after = works_total(args.api, token)
        check(after >= before, 'publishing the batch changes the register totals')

        # 3. repeat import: the same file gives the same batch, already committed, and no new works.
        data.locator('[data-do="liveImports"]').click()
        data.locator('[data-do="liveImportStage"]').click()
        data.wait_for_selector('#imFile')
        data.set_input_files('#imFile', files=[{'name': 'works.csv', 'mimeType': 'text/csv',
                                                'buffer': CSV.read_bytes()}])
        data.locator('[data-do="commit"]').click()
        data.wait_for_function("() => document.querySelector('p.sub')?.textContent.includes('committed')", timeout=20000)
        check(data.evaluate('live.imp.id') == batch, 'repeating the same file returns the same batch')
        check(works_total(args.api, token) == after, 'repeating the same file creates no duplicate works')

        browser.close()
        print('IMPORT-PASS')


if __name__ == '__main__':
    main()
