"""Reviewed JSON import in a real browser on a disposable database."""

import csv
from hashlib import sha256
import json
from pathlib import Path
from uuid import uuid4

from playwright.sync_api import expect


def run(browser, api, tokens):
    fixture = Path(__file__).resolve().parents[1] / 'backend/examples/works.csv'
    with fixture.open(encoding='utf-8', newline='') as source:
        row = next(csv.DictReader(source))
    suffix = uuid4().hex[:12]
    code = f'KW-QA-{suffix}'
    row.update(code=code, name='Synthetic browser register work', coveredQty='0')
    payload = json.dumps([row]).encode()
    filename = f'register-{suffix}.json'
    errors = []

    def sign_in(role, route):
        page = browser.new_page(viewport={'width': 1280, 'height': 800})
        page.on('pageerror', lambda error: errors.append(error.name))
        page.goto(f'http://localhost:5173/#{route}')
        page.locator('#useToken').click()
        page.locator('#liveOrigin').fill(api)
        page.locator('#liveToken').fill(tokens[role])
        page.locator('#login button[type=submit]').click()
        expect(page.locator('#logout')).to_be_visible()
        return page

    def menu(page, name):
        page.get_by_role('navigation').get_by_role('link', name=name, exact=True).click()

    def publish_button(page):
        return page.get_by_role('button', name='Publish reviewed register', exact=True)

    data = sign_in('data', 'imports')

    def stage(name, content, state):
        menu(data, 'Data sources')
        data.locator('input[type=file]').set_input_files({
            'name': name, 'mimeType': 'application/json', 'buffer': content,
        })
        data.get_by_role('button', name='Check file', exact=True).click()
        heading = data.get_by_role('heading', name=name, exact=True)
        warning = data.locator('#warning:not([hidden])')
        expect(heading.or_(warning)).to_be_visible()
        expect(warning).to_have_count(0)
        expect(data.get_by_text(state, exact=True)).to_be_visible()
        expect(publish_button(data)).to_have_count(0)
        return data.url

    missing = json.dumps([dict(row, capQty=None)]).encode()
    stage(f'missing-{suffix}.json', missing, 'Missing information')
    expect(data.get_by_text('Record 1 · capQty · Missing capQty', exact=True)).to_be_visible()

    malformed = ('{"code":' + json.dumps(code) + ',"name":').encode()
    stage(f'malformed-{suffix}.json', malformed, 'Invalid data')
    expect(data.get_by_text('File · record · Malformed JSON', exact=True)).to_be_visible()

    duplicates = json.dumps([row, row]).encode()
    stage(f'duplicate-{suffix}.json', duplicates, 'Invalid data')
    expect(data.get_by_text('Record 2 · record · Duplicate work code', exact=True)).to_be_visible()

    batch_url = stage(filename, payload, 'Ready for review')
    expect(data.get_by_text('1 valid · 0 issues', exact=True)).to_be_visible()

    pd = sign_in('pd', 'works')
    pd.get_by_role('searchbox', name='Search works').fill(code)
    expect(pd.locator('#count')).to_have_text('0 / 0 works')
    menu(pd, 'Data sources')
    expect(pd.get_by_role('heading', name='Data sources', exact=True)).to_be_visible()
    pd.get_by_role('link', name=filename, exact=True).click()
    expect(pd).to_have_url(batch_url)
    expect(pd.get_by_text('Ready for review', exact=True)).to_be_visible()
    expect(pd.locator('summary', has_text=code)).to_contain_text(row['name'])
    expect(pd.get_by_text(f'SHA-256 · {sha256(payload).hexdigest()}', exact=True)).to_be_visible()
    with pd.expect_download() as download:
        pd.get_by_role('button', name='Download original', exact=True).click()
    assert download.value.suggested_filename == filename
    assert download.value.path().read_bytes() == payload
    publish_button(pd).click()
    expect(pd.get_by_text('Published', exact=True)).to_be_visible()
    expect(publish_button(pd)).to_have_count(0)
    expect(pd.locator('#warning')).to_be_hidden()

    assert stage(filename, payload, 'Published') == batch_url

    menu(pd, 'Works register')
    pd.get_by_role('searchbox', name='Search works').fill(code)
    expect(pd.locator('#count')).to_have_text('1 / 1 works')
    result = pd.locator('#results .work-row', has_text=code)
    expect(result).to_contain_text(row['name'])
    work_href = result.get_attribute('href')

    menu(pd, 'Overview')
    heatmap = pd.locator('#heatmap')
    heatmap.get_by_role('button', name='Work', exact=True).click()
    heatmap.get_by_role('button', name=f'{code} · Measured · 1/1', exact=True).click()
    expect(heatmap.locator('#drill').get_by_role('link', name=f'{code} · {row["name"]}')).to_have_attribute('href', work_href)
    expect(pd.locator('#warning')).to_be_hidden()

    data.close()
    pd.close()
    assert not errors, errors
    print('PASS browser JSON import validation, second-officer review, replay, register and heatmap')
