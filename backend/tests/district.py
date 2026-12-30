"""Chromium exercise of the district tools, using the journey's isolated database."""
from datetime import date, timedelta
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import os
from pathlib import Path
import sys
from threading import Thread
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'tools'))
from dev import public_file


class Site(BaseHTTPRequestHandler):
    def do_GET(self):
        target = public_file(self.path)
        if not target:
            self.send_error(404)
            return
        self.send_response(200)
        mime = {'.html': 'text/html', '.css': 'text/css'}.get(target.suffix, 'text/javascript')
        self.send_header('Content-Type', mime + '; charset=utf-8')
        self.end_headers()
        self.wfile.write(target.read_bytes())

    def log_message(self, *args):
        pass


def district(tokens, claim_id):
    origin = urlsplit(os.environ['KW_ORIGIN'])
    assert origin.hostname == '127.0.0.1'
    errors = []
    with ThreadingHTTPServer((origin.hostname, origin.port), Site) as server, sync_playwright() as playwright:
        Thread(target=server.serve_forever, daemon=True).start()
        browser = playwright.chromium.launch(executable_path=os.environ['KW_BROWSER'])
        try:
            def open_page(role, route):
                page = browser.new_page(viewport={'width': 375, 'height': 812})
                page.set_default_timeout(10000)
                page.on('pageerror', lambda error: errors.append(str(error)))
                page.goto(os.environ['KW_ORIGIN'] + '/#' + route)
                page.locator('#useToken').click()
                page.locator('#liveOrigin').fill(os.environ['KW_URL'])
                page.locator('#liveToken').fill(tokens[role])
                page.locator('#login button[type=submit]').click()
                page.locator('.shell #page:not([aria-busy])').wait_for()
                expect(page.locator('#warning')).to_be_hidden()
                return page

            route = 'finance/' + claim_id
            data = open_page('data', route)
            accounts = open_page('acc', route)
            credit = None
            for kind, expected in [('credit', 'Settled'), ('reversal', 'Reopened')]:
                form = data.locator('form').filter(has_text='Record ' + kind)
                form.locator('[name=reference]').fill('UI-' + kind)
                form.locator('[name=amount]').fill('50000.00')
                if kind == 'reversal':
                    form.locator('[name=originalId]').fill(credit)
                form.locator('button').click()
                output = form.locator('output')
                expect(output).to_contain_text('Event ID')
                if kind == 'credit':
                    credit = output.inner_text().split(' · ')[1]

                accounts.locator('#reload').click()
                accounts.locator('[name=amount]').fill('50000')
                accounts.locator('[name=reason]').fill('UI matching')
                accounts.get_by_text('Confirm match', exact=True).click()
                expect(accounts.locator('#page h2').filter(has_text=expected)).to_be_visible()
                expect(accounts.locator('#page')).to_contain_text('UI-' + kind)
            print('PASS credit, settlement and reversal across data and accounts screens')

            officer = open_page('aee', 'planning')
            tomorrow = (date.today() + timedelta(days=2)).isoformat()
            form = officer.locator('form').filter(has_text='Preview route')
            form.locator('[name=taskIds]').first.check()
            form.locator('[name=depot]').fill('Office')
            form.locator('[name=start]').fill(tomorrow + 'T09:00')
            form.locator('[name=end]').fill(tomorrow + 'T16:00')
            form.locator('button').click()
            officer.locator('[name=note]').fill('Site inspection')
            officer.get_by_text('Publish plan', exact=True).click()
            expect(officer.locator('#page')).to_contain_text('Visit plan published')
            officer.get_by_text('New preview', exact=True).click()
            form = officer.locator('form').filter(has_text='Estimate impact')
            form.locator('[name=taskIds]').first.check()
            form.locator('[value=verification_pending]').check()
            form.locator('button').click()
            expect(officer.locator('#page')).to_contain_text('Projected impact')
            print('PASS visit planning, publication and intervention scenario')

            pd = open_page('pd', 'reports')
            with pd.expect_download() as download:
                pd.get_by_text('Download CSV', exact=True).click()
            assert 'KW-001' in download.value.path().read_text()
            pd.locator('[name=workId]').select_option(label='KW-001')
            pd.get_by_text('Filter events', exact=True).click()
            expect(pd.locator('#page')).to_contain_text('CreditMatched')
            pd.locator('a[href="#admin"]').click()
            pd.locator('a[href="#admin/calendars"]').click()
            pd.locator('[name=name]').fill('UI calendar')
            pd.locator('[name=orderRef]').fill('UI-1')
            pd.locator('[name=opens]').fill('09:00')
            pd.locator('[name=closes]').fill('17:00')
            pd.get_by_text('Create calendar', exact=True).click()
            expect(pd.locator('#page')).to_contain_text('UI calendar')
            data.locator('a[href="#admin"]').click()
            data.locator('[name=start]').fill(tomorrow)
            data.locator('[name=clause]').fill('UI-2')
            data.locator('[name=progress]').fill('7500')
            data.locator('[name=minutes]').fill('120')
            data.locator('[name=source]').set_input_files({
                'name': 'test-rule.pdf', 'mimeType': 'application/pdf', 'buffer': b'%PDF-1.4\n%UI rule\n%%EOF'
            })
            data.get_by_text('Save draft', exact=True).click()
            expect(data.locator('#page summary')).to_contain_text('Draft')
            pd.locator('a[href="#admin/rules"]').click()
            pd.locator('#page summary').click()
            pd.locator('[name=decision]').select_option('reject')
            pd.locator('[name=reason]').fill('Test only')
            pd.locator('[name=testRunRef]').fill('UI-3')
            pd.get_by_text('Confirm review', exact=True).click()
            expect(pd.locator('#page summary')).to_contain_text('Rejected')
            pd.locator('a[href="#admin/assignments"]').click()
            pd.locator('[name=orderRef]').fill('UI-4')
            pd.locator('[name=startsAt]').fill(tomorrow + 'T09:00')
            pd.locator('[name=endsAt]').fill(tomorrow + 'T17:00')
            pd.locator('#page details').filter(has_text='Narrow the inherited scope').locator('summary').click()
            pd.locator('[name=limit]').fill('12.34')
            pd.get_by_text('Record additional duty', exact=True).click()
            duty = pd.locator('#page details').filter(has_text='UI-4')
            duty.locator('summary').click()
            expect(duty).to_contain_text('₹12.34')
            duty.locator('[name=note]').fill('End test')
            duty.get_by_text('Revoke duty', exact=True).click()
            expect(duty).to_contain_text('Revoked')
            print('PASS independent policy review, limited acting duty and revocation')
            pd.locator('a[href="#admin/calendars"]').click()
            expect(pd.locator('#page')).to_contain_text('UI calendar')
            pd.locator('#language').click()
            expect(pd.locator('#page')).to_contain_text('வேலை நேரம்')
            assert not errors, errors
            print('PASS authenticated CSV, audit filters and bilingual calendar')
        finally:
            browser.close()
            server.shutdown()
