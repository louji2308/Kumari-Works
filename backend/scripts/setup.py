"""Create private local Compose settings and upgrade existing local setups."""
from base64 import b64encode
import os
from pathlib import Path
import re
import secrets


def authenticator_setting():
    key = b64encode(secrets.token_bytes(32)).decode('ascii')
    return f'KW_SECRET_KEY={key}\n'


settings = Path(__file__).resolve().parents[1] / '.env'
try:
    descriptor = os.open(settings, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
except FileExistsError:
    # A persisted database needs the original database password and TOTP key.
    with settings.open('r+', encoding='utf-8') as file:
        contents = file.read()
        if not re.search(r'^[ \t]*(?:export[ \t]+)?KW_SECRET_KEY[ \t]*=', contents, re.M):
            separator = '' if not contents or contents.endswith('\n') else '\n'
            file.write(separator + authenticator_setting())
            print('Added authenticator configuration to the existing local settings.')
        else:
            print('Kept existing local settings.')
else:
    with os.fdopen(descriptor, 'w', encoding='utf-8') as file:
        file.write(f'KW_DB_PASSWORD={secrets.token_hex(24)}\n'
                   f'{authenticator_setting()}'
                   'KW_ORIGIN=http://localhost:5173\n')
    print('Wrote local database and authenticator configuration.')
