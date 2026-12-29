import os,secrets,pathlib
p=pathlib.Path(__file__).resolve().parents[1]/'.env'
if not p.exists():
    with open(p,'x') as f:
        os.chmod(p,0o600)
        f.write('KW_DB_PASSWORD='+secrets.token_hex(24)+'\nKW_ORIGIN=http://localhost:5173\n')
    print('Wrote local database configuration.')
else:print('Kept existing .env file.')
