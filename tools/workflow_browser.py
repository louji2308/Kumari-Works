"""Multi-officer UI journey for a fresh, disposable test database. Runs after login checks."""
from datetime import datetime
from urllib.request import Request, urlopen
import json

from playwright.sync_api import expect


def run(browser, api, tokens):
    origin = 'http://localhost:5173/'
    request = Request(api + '/api/v1/works?q=KW-001', headers={'Authorization': 'Bearer ' + tokens['pd']})
    with urlopen(request, timeout=10) as response:
        work_id = json.load(response)['items'][0]['id']
    now = datetime.now().isoformat(timespec='minutes')
    errors = []

    def sign_in(role, route):
        page = browser.new_page(viewport={'width': 375 if role == 'ae' else 1280, 'height': 800})
        page.set_default_timeout(8000)
        page.on('pageerror', lambda error: errors.append(error.name))
        page.on('dialog', lambda dialog: dialog.accept())
        page.goto(origin + '#' + route)
        page.locator('#useToken').click()
        page.fill('#liveOrigin', api)
        page.fill('#liveToken', tokens[role])
        page.locator('#login button[type=submit]').click()
        page.locator('#logout').wait_for()
        ready(page)
        return page

    def ready(page):
        page.locator('#page:not([aria-busy])').wait_for()
        expect(page.locator('#warning')).to_be_hidden()

    def submit(view, name, **values):
        page = view
        # Match the summary itself, even if a browser exposes it as a button.
        summary = page.get_by_text(name, exact=True).filter(visible=True).first
        summary.click()
        form = page.locator('details[open] form').filter(has=page.get_by_role('button', name=name, exact=True))
        for key, value in values.items():
            control = form.locator(f'[name="{key}"]')
            if key == 'file':
                control.set_input_files(value)
            elif key == 'proof':
                control.select_option(index=0)
            elif key == 'accept':
                control.select_option(value)
            else:
                control.fill(value)
        before = page.locator('#page').element_handle()
        form.locator('[type="submit"]').click()
        page.wait_for_function('old => !old.isConnected || !document.querySelector("#warning").hidden', arg=before)
        ready(page)

    page = sign_in('ae', 'evidence/' + work_id)
    submit(page, 'Upload evidence', kind='Inspection', file={
        'name': 'inspection.pdf', 'mimeType': 'application/pdf', 'buffer': b'%PDF-1.4\n%Synthetic QA\n%%EOF'
    })
    expect(page.locator('#page')).to_contain_text('Pending')
    page.close()

    page = sign_in('qc', 'evidence/' + work_id)
    submit(page, 'Review evidence', accept='yes', reason='Reviewed field report')
    expect(page.locator('#page')).to_contain_text('Accepted')
    page.close()

    page = sign_in('ae', 'measurements/' + work_id)
    submit(page, 'Record measurement', bookRef='MB-1', page='3', toQty='800', measuredAt=now, proof=True)
    page.close()
    page = sign_in('aee', 'measurements/' + work_id)
    submit(page, 'Check measurement', accept='yes', reason='Verified 800 m', proof=True)
    expect(page.locator('#page')).to_contain_text('Verified')
    page.close()

    page = sign_in('prep', 'claims/' + work_id)
    submit(page, 'Reserve draft', payeeRef='TEST-CONTRACTOR', qty='200', proof=True)
    claim = page.url.split('#')[1]
    assert claim.startswith('claim/')
    submit(page, 'Submit claim', note='Submit for inspection')
    page.close()

    def inspect(accepted):
        page = sign_in('aee', claim)
        submit(page, 'Record inspection', accept=accepted, visitAt=now, remarks='Field review', proof=True)
        page.close()

    def revise():
        page = sign_in('prep', claim)
        submit(page, 'Revise claim', proof=True)
        submit(page, 'Submit claim', note='Correction complete')
        page.close()

    inspect('no')
    revise()
    inspect('yes')
    page = sign_in('review', claim)
    submit(page, 'Return for correction', field='Page', reason='Clarify book reference')
    page.close()
    revise()
    inspect('yes')
    page = sign_in('review', claim)
    submit(page, 'Complete scrutiny', proof=True)
    page.close()
    page = sign_in('bdo', claim)
    submit(page, 'Approve claim', reason='Approval recorded', proof=True)
    expect(page.locator('#page')).to_contain_text('Approved')
    expect(page.locator('#page')).to_contain_text('₹2,50,000')
    page.close()
    assert not errors, errors
    print('PASS browser upload, QC, independent measurement, inspection, return, revision and approval')
