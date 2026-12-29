"""Work-level authorisation. Runs after tests/journey.py against the same disposable test instance.

Identities: pd has district reach (all 8 works). ae-pipe is an engineer limited to schemes=["PIPE"].
In examples/works.csv the PIPE works are KW-001 and KW-007. Every other work must be hidden from ae-pipe,
and a hidden record must answer 404, the same as a missing one.
"""
from datetime import datetime, timedelta
import os, json, urllib.request, urllib.error, uuid, pathlib

root = pathlib.Path(__file__).resolve().parents[1]
tokens = json.load(open(os.environ['KW_KEYS']))
url = os.environ.get('KW_URL', 'http://127.0.0.1:8080') + '/api/v1/'
failures = []


def call(path, role, method='GET', body=None):
    headers = {'Authorization': 'Bearer ' + tokens[role]}
    data = None
    if body is not None:
        headers.update({'Content-Type': 'application/json', 'Idempotency-Key': str(uuid.uuid4())})
        data = json.dumps(body).encode()
    req = urllib.request.Request(url + path, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=20) as res:
            return res.status, json.loads(res.read() or b'null')
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read() or b'null')


def expect(cond, label):
    print(('PASS ' if cond else 'FAIL ') + label)
    if not cond:
        failures.append(label)


status, page = call('works?limit=100', 'pd')
assert status == 200
everything = page['items']
assert len(everything) >= 8, 'district reach must see at least the eight sample works'
by_code = {w['code']: w['id'] for w in everything}
pipe = {w['code'] for w in everything if w['scheme'] == 'PIPE'}
others = [w for w in everything if w['scheme'] != 'PIPE']
assert pipe and others, 'test data needs both PIPE and non-PIPE works'
expect(True, f'district identity pd sees {len(everything)} works')

status, page = call('works?limit=100', 'ae-pipe')
codes = {w['code'] for w in page['items']}
expect(status == 200 and codes == pipe, f'ae-pipe register holds exactly the PIPE works, got {sorted(codes)}')
expect(page['total'] == len(pipe), 'ae-pipe total counts only visible works')

status, dash = call('dashboard', 'ae-pipe')
expect(status == 200 and dash['works'] == len(pipe), 'ae-pipe dashboard counts only visible works')

hidden = others[0]['id']
visible = next(w['id'] for w in everything if w['scheme'] == 'PIPE')
visible_pipe = {by_code[c] for c in pipe}
for path in [f'works/{hidden}', f'works/{hidden}/eligibility', f'works/{hidden}/tasks',
             f'works/{hidden}/claims', f'works/{hidden}/history', f'works/{hidden}/evidence']:
    status, _ = call(path, 'ae-pipe')
    expect(status == 404, f'ae-pipe cannot read hidden work via {path} (got {status})')

for path in [f'works/{visible}', f'works/{visible}/eligibility', f'works/{visible}/tasks']:
    status, _ = call(path, 'ae-pipe')
    expect(status == 200, f'ae-pipe can read visible work via {path} (got {status})')

status, _ = call('eligibility/preview', 'ae-pipe', 'POST', {'workIds': [hidden]})
expect(status in (404, 422), f'ae-pipe preview of hidden work is refused (got {status})')

status, tasks = call('tasks?limit=100', 'ae-pipe')
task_works = {t['workId'] for t in tasks['items']}
expect(status == 200 and task_works <= visible_pipe, 'ae-pipe task queue holds only visible works')

status, claims = call('claims?limit=100', 'ae-pipe')
claim_works = {c['workIds'][0] for c in claims['items']}
expect(status == 200 and claim_works <= visible_pipe, 'ae-pipe claims list holds only visible works')

status, changes = call('mobile/changes?since=0', 'ae-pipe')
change_works = {c.get('workId') for c in changes['changes']}
expect(status == 200 and change_works <= visible_pipe, 'ae-pipe change feed holds only visible works')

status, _ = call(f'works/{hidden}/measurements', 'ae-pipe')
expect(status == 404, f'ae-pipe cannot list measurements of hidden work (got {status})')

status, _ = call('payments', 'ae-pipe')
expect(status == 403, 'ae-pipe without finance permission is still refused')

status, engineer = call('me', 'ae-pipe')
assert status == 200
start = datetime.fromisoformat(page["asOf"].replace("Z", "+00:00")) + timedelta(hours=1)
status, _ = call('tasks/follow-ups', 'pd', 'POST', dict(workId=hidden, assignmentId=engineer['assignmentIds'][0],
                                                        dueAt=start.isoformat(), note='Check hidden assignment'))
expect(status == 409, 'follow-up cannot be assigned outside the recipient scope')
order = dict(officerId=engineer['officerId'], role='ae', acting=True, orderRef='DUTY-1',
             blockIds=[], schemes=[], startsAt=start.isoformat(), endsAt=(start + timedelta(days=1)).isoformat())
status, duty = call('assignments', 'pd', 'POST', order)
expect(status == 201 and duty['schemes'] == ['PIPE'], 'an empty order inherits the base scope')
block = next(w['blockId'] for w in everything if w['scheme'] == 'PIPE')
status, duty = call('assignments', 'pd', 'POST', dict(order, blockIds=[block], orderRef='DUTY-2'))
expect(status == 201 and duty['blockIds'] == [block] and duty['schemes'] == ['PIPE'],
       'narrowing a block retains the scheme restriction')
status, _ = call('assignments', 'pd', 'POST', dict(order, schemes=[others[0]['scheme']], orderRef='DUTY-3'))
expect(status == 409, 'delegation cannot widen base scope')

if failures:
    raise SystemExit('Scope tests failed: ' + '; '.join(failures))
print('PASS work-level scope checks')
