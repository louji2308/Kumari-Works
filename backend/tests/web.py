"""Run the web application journeys against a separate freshly seeded database."""
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
from threading import Thread
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import sync_playwright

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'tools'))
from dev import Handler, ThreadingHTTPServer
import import_browser
import ui_smoke
import workflow_browser


def run(exe, env, api_process):
    password = secrets.token_urlsafe(24)
    username = 'browser.test'
    uri = subprocess.check_output([exe, 'enroll', 'pd', username], input=password + '\n',
                                  text=True, stderr=subprocess.DEVNULL, env=env)
    secret = parse_qs(urlsplit(uri).query)['secret'][0]
    tokens = json.loads(Path(env['KW_KEYS']).read_text(encoding='utf-8'))
    api = env['KW_URL']
    with ThreadingHTTPServer(('127.0.0.1', 5173), Handler) as server, sync_playwright() as playwright:
        Thread(target=server.serve_forever, daemon=True).start()
        browser = playwright.chromium.launch(executable_path=env['KW_BROWSER'])
        try:
            ui_smoke.run(browser, api, username, password, secret)
            workflow_browser.run(browser, api, tokens)
            import_browser.run(browser, api, tokens)
            api_process.terminate()
            api_process.wait(timeout=12)
            ui_smoke.run(browser, api, username, password, secret, offline=True)
        finally:
            browser.close()
            server.shutdown()
