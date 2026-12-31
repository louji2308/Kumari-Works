"""Fast project structure check. No Docker, database, Go or third-party modules needed."""
import csv
import json
from pathlib import Path
import sys
sys.dont_write_bytecode = True
import dev

root = Path(__file__).resolve().parents[1]

def check(ok, message):
    if not ok:
        raise SystemExit('Check failed: '+message)

for name in ('AGENTS.md','README.md','docs/NEXT.md','backend/go.mod','backend/compose.yaml',
             'frontend/index.html','backend/cmd/kw/main.go','backend/api/openapi.yaml',
             'backend/integration/client.mjs','.github/workflows/ci.yml'):
    check((root/name).is_file(), 'missing '+name)
for name in ('tasks','extensions','settings'):
    data=json.loads((root/'.vscode'/(name+'.json')).read_text(encoding='utf8'))
    if name=='tasks':
        for t in data['tasks']:
            check((root/t['args'][0]).is_file(),t['label'])
check(dev.public_file('/') == root/'frontend/index.html','officer app route')
check(dev.public_file('/admin.html') == root/'frontend/admin.html','administration page route')
for asset in ('app.css', 'app.js', 'admin.js', 'works.js', 'workflow.js', 'district.js', 'imports.js',
              'identity.js', 'ui.js', 'datasources.js', 'images/tamil-nadu-emblem.png', 'images/kanniyakumari-sunrise.webp'):
    check(dev.public_file('/'+asset) == root/'frontend'/asset, 'missing web asset '+asset)
check(dev.public_file('/integration/client.mjs') == root/'backend/integration/client.mjs','client alias')
for path in ('/../backend/.env','/.env','/backend/go.mod','/%2e%2e/backend/compose.yaml','/AGENTS.md'):
    check(dev.public_file(path) is None, 'unexpected access to '+path)
with (root/'backend/api/runtime.csv').open(encoding='utf8',newline='') as f:
    routes=[(r['method'],r['path']) for r in csv.DictReader(f)]
server=json.loads((root/'backend/internal/service/routes.json').read_text(encoding='utf8'))
embedded=[(r['Method'],r['Path']) for r in server['routes']]
check(len(routes)==len(set(routes)) and set(routes)==set(embedded), 'API index differs from the backend')
for path in ('/me','/dashboard','/works','/works/{workId}/eligibility','/imports'):
    check(('GET',path) in routes, 'missing route '+path)
with (root/'backend/examples/works.csv').open(encoding='utf8',newline='') as f:
    works=list(csv.DictReader(f))
check(any(w['code']=='KW-001' for w in works),'missing reference work')
print('PASS project structure, VS Code tasks, static routes and API inventory')
print(f'{len(routes)} API operations indexed and {len(works)} synthetic works in the CSV.')
print('This check does not start the app or exercise the live API.')
