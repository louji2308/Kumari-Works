"""Kumari Works local launcher. Python standard library, no package install."""
from __future__ import annotations
import argparse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import json
import mimetypes
import os
import shutil
import subprocess
import sys
import time
from urllib.parse import urlsplit, unquote
from urllib.request import build_opener, ProxyHandler

ROOT = Path(__file__).resolve().parents[1]
BACK = ROOT / 'backend'
SITE = ROOT / 'frontend'
WEB = 'http://localhost:5173/'
HEALTH = 'http://127.0.0.1:8080/healthz'
PROJECT = 'kumari-works-dev'
LOCAL = build_opener(ProxyHandler({}))


def public_file(request_path):
    path = unquote(urlsplit(request_path).path)
    if path == '/integration/client.mjs':
        return BACK / 'integration/client.mjs'
    if path == '/':
        path = '/index.html'
    if not path.startswith('/') or any(c in path for c in ('\\', ':', '\x00')):
        return None
    parts = path[1:].split('/')
    if any(not part or part.startswith('.') for part in parts):
        return None
    target = SITE.joinpath(*parts).resolve()
    if not target.is_relative_to(SITE.resolve()) or not target.is_file():
        return None
    return target


class Handler(BaseHTTPRequestHandler):
    def serve(self, send_body):
        if self.headers.get('Host','').lower() not in (
            'localhost:5173', '127.0.0.1:5173'
        ):
            self.send_error(403)
            return
        try:
            f = public_file(self.path)
            if f is None:
                self.send_error(404)
                return
            data = f.read_bytes()
        except (OSError, ValueError):
            self.send_error(404)
            return
        mime = {'.html': 'text/html; charset=utf-8', '.js': 'text/javascript',
                '.mjs': 'text/javascript', '.css': 'text/css'}.get(f.suffix.lower())
        self.send_response(200)
        self.send_header('Content-Type', mime or mimetypes.guess_type(f.name)[0] or 'application/octet-stream')
        self.send_header('Content-Length', str(len(data)))
        self.send_header('Cache-Control', 'no-store')
        self.send_header('X-Content-Type-Options', 'nosniff')
        self.end_headers()
        if send_body:
            self.wfile.write(data)

    def do_GET(self):
        self.serve(True)

    def do_HEAD(self):
        self.serve(False)

    def log_message(self, fmt, *args):
        pass


def compose(*args):
    if not shutil.which('docker'):
        raise SystemExit('Docker is missing. Start Docker Desktop or run the Dashboard only task.')
    cmd = ['docker','compose','-p',PROJECT,'-f','compose.yaml']
    # The cloud proxy CA is trusted in the host, but not in the base image.
    # Supply the host trust bundle just for module downloads.
    override = None
    if '--build' in args and os.environ.get('CODEX_PROXY_CERT'):
        bundle = Path('/etc/ssl/certs/ca-certificates.crt')
        if bundle.is_file():
            override = json.dumps({
                'secrets': {'build_ca': {'file': str(bundle)}},
                'services': {service: {'build': {'secrets': ['build_ca']}}
                             for service in ('initialize', 'api', 'worker')},
            })
            cmd.extend(['-f', '-'])
    subprocess.run([*cmd, *args], cwd=BACK, input=override, text=True, check=True)


def reachable(url, expected=None):
    try:
        with LOCAL.open(url, timeout=2) as res:
            return res.status == 200 and (expected is None or res.read(80).strip()==expected)
    except OSError:
        return False


def start_backend():
    if not shutil.which('docker'):
        raise SystemExit('Docker is missing. Install Docker Desktop or run the Dashboard only task.')
    subprocess.run([sys.executable,'scripts/setup.py'],cwd=BACK,check=True)
    compose('up','-d','--build')
    for _ in range(45):
        if reachable(HEALTH, b'ok'):
            print('API is ready at '+HEALTH,flush=True)
            return
        time.sleep(1)
    raise SystemExit('The API did not become ready. Run the Backend logs task.')


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('action',choices=('web','backend','start','status','stop','logs'))
    action = p.parse_args().action
    if action == 'status':
        ready = True
        for name,url,expected in [('Frontend',WEB,None),('API',HEALTH,b'ok')]:
            ok = reachable(url,expected)
            print(name, 'responding' if ok else 'unavailable', url)
            ready &= ok
        print('These are reachability checks. They do not prove that dashboard data comes from the API.')
        return 0 if ready else 1
    if action in ('logs','stop'):
        if not (BACK/'.env').exists():
            raise SystemExit('No backend/.env found. Restore the matching local configuration first.')
        if action == 'stop':
            compose('down')
        else:
            compose('logs','--tail','60','initialize','api','worker')
        return 0
    if action == 'backend':
        start_backend()
        return 0
    try:
        server = ThreadingHTTPServer(('127.0.0.1',5173),Handler)
    except OSError as exc:
        raise SystemExit(f'Cannot use port 5173. Stop an existing dashboard task before starting another. {exc}')
    with server:
        if action == 'start':
            start_backend()
        print(f'Open {WEB} in your browser. Press Ctrl+C here to stop the frontend.',flush=True)
        print('Sign in with an enrolled local identity or a synthetic test token.',flush=True)
        server.serve_forever()
    return 0


if __name__ == '__main__':
    try:
        sys.exit(main())
    except KeyboardInterrupt:
        print('Local launcher stopped. Existing Docker services are left running.')
    except subprocess.CalledProcessError as exc:
        sys.exit(f'{exc.cmd[0]} failed. Check the messages above and that Docker Desktop is running.')
