"""Local HTTPS pilot on this laptop: start, stop, check and bootstrap the identity administrator.

Standard library only. Runs the pilot Compose project `kumari-pilot` from backend/compose.pilot.yaml.
Secrets, the pilot CA and TLS keys live in .local/pilot (git-ignored, readable only by the current
Windows user). This script never prints secret values. The one-time administrator invitation is
written to .local/pilot/admin-invitation.json for you to open privately.

Commands (from the repository root):
  python tools/pilot.py setup          create or refresh private settings, CA and certificate
  python tools/pilot.py trust          trust the pilot CA for the current Windows user only
  python tools/pilot.py start          setup, build and start the pilot, then wait for HTTPS
  python tools/pilot.py status         show containers, HTTPS reachability and database mode
  python tools/pilot.py verify         run HTTPS, API, static asset and database checks
  python tools/pilot.py invite-admin   issue the first identity administrator invitation
  python tools/pilot.py logs           show recent service logs
  python tools/pilot.py stop           stop containers and keep the database volume
"""
from __future__ import annotations

import argparse
import http.client
import ipaddress
import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import ssl
import subprocess
import sys
import time
from base64 import b64encode

ROOT = Path(__file__).resolve().parents[1]
BACK = ROOT / 'backend'
PRIVATE = ROOT / '.local' / 'pilot'
TLS = PRIVATE / 'tls'
ENV_FILE = PRIVATE / 'pilot.env'
INVITE_FILE = PRIVATE / 'admin-invitation.json'
CA_CERT = TLS / 'ca.crt'
CA_KEY = TLS / 'ca.key'
LEAF_CERT = TLS / 'pilot.crt'
LEAF_KEY = TLS / 'pilot.key'
LEAF_IP = TLS / 'leaf-ip.txt'
PROJECT = 'kumari-pilot'
PORT = 8443
ADMIN_USERNAME = 'loujan.admin'
ENV_ORDER = ('KW_DB_PASSWORD', 'KW_SECRET_KEY', 'KW_ORIGIN', 'KW_PILOT_BIND')
OPENSSL_FALLBACKS = (r'C:\Program Files\Git\usr\bin\openssl.exe',
                     r'C:\Program Files\Git\mingw64\bin\openssl.exe')


def fail(message: str):
    raise SystemExit(message)


def openssl_path() -> str:
    found = shutil.which('openssl')
    if found:
        return found
    for candidate in OPENSSL_FALLBACKS:
        if Path(candidate).is_file():
            return candidate
    fail('openssl is required. Install Git for Windows or add openssl to PATH.')


def run_openssl(*args: str):
    try:
        subprocess.run([openssl_path(), *args], check=True, capture_output=True, text=True)
    except subprocess.CalledProcessError as exc:
        fail(f'openssl failed: {exc.stderr.strip()[:300]}')


def current_user() -> str:
    domain = os.environ.get('USERDOMAIN')
    name = os.environ.get('USERNAME')
    if not name:
        fail('Cannot identify the current Windows user for private file permissions.')
    return f'{domain}\\{name}' if domain else name


def restrict(path: Path):
    """Limit a private file or folder to the current user. Windows ACLs; ignored elsewhere."""
    if os.name != 'nt':
        os.chmod(path, 0o700 if path.is_dir() else 0o600)
        return
    # Folders take inheritance flags. Files must not, or icacls can leave an empty ACL.
    grant = f'{current_user()}:(OI)(CI)F' if path.is_dir() else f'{current_user()}:F'
    result = subprocess.run(['icacls', str(path), '/inheritance:r', '/grant:r', grant],
                            capture_output=True, text=True)
    if result.returncode != 0:
        fail(f'Could not restrict permissions on {path.name}.')


def ensure_private_dirs():
    for folder in (PRIVATE, TLS):
        folder.mkdir(parents=True, exist_ok=True)
        restrict(folder)


def write_private(path: Path, text: str):
    temporary = path.with_name(path.name + '.tmp')
    descriptor = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(descriptor, 'w', encoding='utf-8', newline='\n') as file:
        file.write(text)
    restrict(temporary)
    os.replace(temporary, path)


def lan_ip() -> str:
    override = os.environ.get('KW_PILOT_HOST', '').strip()
    if override:
        address = override
    else:
        # Connecting a UDP socket sends nothing. It only selects the route's local address.
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as probe:
            try:
                probe.connect(('192.0.2.1', 9))
            except OSError:
                fail('No network route found. Connect the laptop to the pilot Wi-Fi, or set KW_PILOT_HOST.')
            address = probe.getsockname()[0]
    parsed = ipaddress.ip_address(address)
    if parsed.version != 4 or not parsed.is_private or parsed.is_loopback or parsed.is_link_local:
        fail(f'{address} is not a private IPv4 address the phone can reach. Set KW_PILOT_HOST to the laptop LAN address.')
    return address


def load_env() -> dict:
    values = {}
    if ENV_FILE.exists():
        for line in ENV_FILE.read_text(encoding='utf-8').splitlines():
            if '=' in line and not line.lstrip().startswith('#'):
                key, _, value = line.partition('=')
                values[key.strip()] = value
    return values


def save_env(values: dict):
    write_private(ENV_FILE, '# Private pilot settings. Keep this file out of Git and back it up securely.\n'
                  + ''.join(f'{key}={values[key]}\n' for key in ENV_ORDER))


def create_ca():
    run_openssl('req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256', '-nodes',
                '-keyout', str(CA_KEY), '-out', str(CA_CERT), '-days', '730', '-sha256',
                '-subj', '/CN=Kumari Works Local Pilot CA',
                '-addext', 'basicConstraints=critical,CA:TRUE,pathlen:0',
                '-addext', 'keyUsage=critical,keyCertSign,cRLSign',
                # Limits this CA to loopback, private IPv4 ranges and localhost. Leaked keys
                # cannot be used for public names.
                '-addext', 'nameConstraints=critical,permitted;IP:127.0.0.0/255.0.0.0,'
                'permitted;IP:10.0.0.0/255.0.0.0,permitted;IP:172.16.0.0/255.240.0.0,'
                'permitted;IP:192.168.0.0/255.255.0.0,permitted;DNS:localhost')
    restrict(CA_KEY)


def create_leaf(ip: str):
    extensions = TLS / 'leaf.ext'
    extensions.write_text(
        f'subjectAltName=IP:{ip},IP:127.0.0.1,DNS:localhost\n'
        'basicConstraints=critical,CA:FALSE\n'
        'keyUsage=critical,digitalSignature\n'
        'extendedKeyUsage=serverAuth\n', encoding='utf-8')
    request = TLS / 'pilot.csr'
    run_openssl('req', '-new', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256', '-nodes',
                '-keyout', str(LEAF_KEY), '-out', str(request), '-subj', '/CN=Kumari Works Pilot')
    run_openssl('x509', '-req', '-in', str(request), '-CA', str(CA_CERT), '-CAkey', str(CA_KEY),
                '-CAcreateserial', '-days', '397', '-sha256', '-extfile', str(extensions),
                '-out', str(LEAF_CERT))
    for leftover in (request, extensions):
        leftover.unlink(missing_ok=True)
    restrict(LEAF_KEY)
    LEAF_IP.write_text(ip, encoding='utf-8')


def setup() -> str:
    ensure_private_dirs()
    ip = lan_ip()
    origin = f'https://{ip}:{PORT}'
    values = load_env()
    # The database password and TOTP key must survive restarts. They are generated only once.
    if not values.get('KW_DB_PASSWORD'):
        values['KW_DB_PASSWORD'] = secrets.token_hex(24)
    if not values.get('KW_SECRET_KEY'):
        values['KW_SECRET_KEY'] = b64encode(secrets.token_bytes(32)).decode('ascii')
    values['KW_ORIGIN'] = origin
    values['KW_PILOT_BIND'] = ip
    save_env(values)
    if not (CA_CERT.exists() and CA_KEY.exists()):
        create_ca()
        print('Created the pilot certificate authority. Install .local/pilot/tls/ca.crt on the phone.')
    if not (LEAF_CERT.exists() and LEAF_KEY.exists()) or not LEAF_IP.exists() \
            or LEAF_IP.read_text(encoding='utf-8').strip() != ip:
        create_leaf(ip)
        print(f'Issued the HTTPS certificate for {ip}.')
    print(f'Pilot origin: {origin}')
    return ip


def compose(*args: str, capture: bool = False):
    command = ['docker', 'compose', '-p', PROJECT, '-f', 'compose.pilot.yaml',
               '--env-file', str(ENV_FILE), *args]
    if not shutil.which('docker'):
        fail('Docker is missing. Start Docker Desktop first.')
    return subprocess.run(command, cwd=BACK, check=True, text=True, capture_output=capture)


def trust_status() -> bool:
    if not CA_CERT.exists():
        return False
    result = subprocess.run(['powershell', '-NoProfile', '-Command', _thumbprint_script(
        'Test-Path -LiteralPath "Cert:\\CurrentUser\\Root\\$thumb"')], capture_output=True, text=True)
    return result.stdout.strip().lower() == 'true'


def _thumbprint_script(final: str) -> str:
    fingerprint = subprocess.run([openssl_path(), 'x509', '-noout', '-fingerprint', '-sha1',
                                  '-in', str(CA_CERT)], capture_output=True, text=True, check=True).stdout
    thumb = fingerprint.split('=', 1)[1].replace(':', '').strip()
    return f'$thumb = "{thumb}"; {final}'


def trust():
    setup()
    if trust_status():
        print('The pilot CA is already trusted for the current Windows user.')
        return
    script = 'Import-Certificate -FilePath $env:KW_PILOT_CA -CertStoreLocation Cert:\\CurrentUser\\Root | Out-Null'
    env = dict(os.environ, KW_PILOT_CA=str(CA_CERT))
    result = subprocess.run(['powershell', '-NoProfile', '-Command', script], env=env, capture_output=True, text=True)
    if result.returncode != 0 or not trust_status():
        fail('The pilot CA was not added to the current-user trust store.')
    print('Trusted the pilot CA for the current Windows user only (no administrator rights used).')


def https(ip: str, path: str, method: str = 'GET', headers: dict | None = None):
    context = ssl.create_default_context(cafile=str(CA_CERT))
    connection = http.client.HTTPSConnection(ip, PORT, context=context, timeout=6)
    try:
        connection.request(method, path, headers=headers or {})
        response = connection.getresponse()
        return response.status, response.read(), response.getheader('Content-Type') or ''
    finally:
        connection.close()


def wait_https(ip: str, seconds: int = 60) -> bool:
    deadline = time.time() + seconds
    while time.time() < deadline:
        try:
            status, body, _ = https(ip, '/healthz')
            if status == 200 and body.strip() == b'ok':
                return True
        except (OSError, ssl.SSLError):
            pass
        time.sleep(1)
    return False


def start():
    ip = setup()
    compose('up', '-d', '--build')
    if not wait_https(ip):
        fail('The pilot API did not answer over HTTPS. Run: python tools/pilot.py logs')
    print(f'Pilot is running at https://{ip}:{PORT}')
    if not trust_status():
        print('The pilot CA is not trusted on this laptop yet. Run: python tools/pilot.py trust')


def stop():
    compose('down')
    print('Stopped the pilot containers. The database volume kumari-pilot-db was kept.')


def status() -> int:
    if not ENV_FILE.exists():
        print('Pilot is not set up. Run: python tools/pilot.py setup')
        return 1
    compose('ps')
    ip = load_env().get('KW_PILOT_BIND', '')
    try:
        code, body, _ = https(ip, '/healthz')
        https_ok = code == 200 and body.strip() == b'ok'
    except (OSError, ssl.SSLError):
        https_ok = False
    print('HTTPS health', 'ok' if https_ok else 'unavailable', f'https://{ip}:{PORT}/healthz')
    mode = database_query("select mode from kw.runtime")
    print('Database mode', mode or 'unavailable')
    return 0 if https_ok and mode == 'pilot' else 1


def database_query(sql: str) -> str:
    try:
        result = compose('exec', '-T', 'db', 'psql', '-U', 'kw', '-d', 'kw', '-v', 'ON_ERROR_STOP=1',
                         '-tAc', sql, capture=True)
    except subprocess.CalledProcessError:
        return ''
    return result.stdout.strip()


def verify() -> int:
    if not ENV_FILE.exists():
        fail('Pilot is not set up. Run: python tools/pilot.py setup')
    ip = load_env()['KW_PILOT_BIND']
    checks = []

    def check(name: str, ok: bool, detail: str = ''):
        checks.append(ok)
        print(('PASS' if ok else 'FAIL'), name, detail)

    try:
        code, body, _ = https(ip, '/healthz')
        check('HTTPS health with the pilot certificate', code == 200 and body.strip() == b'ok', f'status {code}')
        code, body, kind = https(ip, '/')
        check('Web app served over HTTPS', code == 200 and 'text/html' in kind, f'status {code}')
        code, body, kind = https(ip, '/integration/client.mjs')
        check('Shared JavaScript client served', code == 200 and 'javascript' in kind, f'status {code}')
        code, body, _ = https(ip, '/api/v1/me')
        check('API reached through the edge (unauthenticated request refused)', code == 401, f'status {code}')
        code, _, _ = https(ip, '/.env')
        check('Private files are not served', code == 404, f'status {code}')
        code, _, _ = https(ip, '/AGENTS.md')
        check('Repository notes are not served', code == 404, f'status {code}')
    except (OSError, ssl.SSLError) as exc:
        check('HTTPS connection', False, type(exc).__name__)
    mode = database_query("select mode from kw.runtime")
    check('Database runtime mode is pilot', mode == 'pilot', mode or 'no answer')
    admin = database_query(
        "select c.state from kw.officer_accounts c join kw.assignments a "
        "on a.officer_id=c.officer_id where a.role_code='identity-admin'")
    check('Identity administrator row exists', admin in ('pending', 'active'), admin or 'none yet')
    print(f'{sum(checks)} of {len(checks)} checks passed.')
    return 0 if checks and all(checks) else 1


def invite_admin():
    if not ENV_FILE.exists():
        fail('Pilot is not set up. Run: python tools/pilot.py setup')
    try:
        result = compose('run', '--rm', '--no-deps', '-T', 'api', 'bootstrap-admin', ADMIN_USERNAME, capture=True)
    except subprocess.CalledProcessError:
        # The CLI message is not printed because it can name accounts. Explain the likely causes instead.
        fail('Bootstrap refused. The first administrator invitation may still be active, or the '
             'administrator is already established. Wait for it to expire, then run this again.')
    try:
        invitation = json.loads(result.stdout)
    except json.JSONDecodeError:
        fail('Bootstrap did not return an invitation. The administrator may already be established.')
    write_private(INVITE_FILE, json.dumps(invitation, indent=2) + '\n')
    print(f'Wrote the one-time invitation to {INVITE_FILE.relative_to(ROOT)} (not printed here).')
    print(f"It expires at {invitation.get('expiresAt', 'an unknown time')} UTC.")


def logs():
    compose('logs', '--tail', '80', 'db', 'initialize', 'api', 'worker', 'edge')


def main() -> int:
    commands = {'setup': lambda: setup() and 0, 'trust': lambda: trust() or 0, 'start': lambda: start() or 0,
                'stop': lambda: stop() or 0, 'status': status, 'verify': verify,
                'invite-admin': lambda: invite_admin() or 0, 'logs': lambda: logs() or 0}
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('command', choices=sorted(commands))
    return commands[parser.parse_args().command]()


if __name__ == '__main__':
    try:
        sys.exit(main())
    except subprocess.CalledProcessError as exc:
        sys.exit(f'{exc.cmd[0]} failed with status {exc.returncode}. Check the messages above.')
