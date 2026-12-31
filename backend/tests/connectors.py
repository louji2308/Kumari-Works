"""Scheduled connectors: a watched folder and an outage feed, run by the one-shot connector command.

Runs after the journey with the API still running. Uses synthetic register rows only. The worker
is simulated by running `kw connectors` in the same environment as the API, which is how the
worker loop calls the same code.
"""
import json,os,pathlib,shutil,subprocess,sys,urllib.error,urllib.request,uuid
tokens=json.load(open(os.environ["KW_KEYS"]))
base=os.environ.get("KW_URL","http://127.0.0.1:8080")+"/api/v1/"
drop=pathlib.Path(os.environ["KW_SOURCE_DIR"])
good=pathlib.Path("examples/works.csv").read_bytes()
exe=sys.argv[1]

def call(method,path,role='pd',body=None,ver=None,expect=None):
    headers={'Authorization':'Bearer '+tokens[role],'Content-Type':'application/json'}
    if method=='POST':headers['Idempotency-Key']=str(uuid.uuid4())
    if ver is not None:headers['If-Match']=f'"{ver}"'
    data=json.dumps(body).encode() if body is not None else None
    try:
        with urllib.request.urlopen(urllib.request.Request(base+path,data=data,headers=headers,method=method),timeout=20) as res:
            assert expect is None,('unexpected success',path,expect)
            return json.load(res)
    except urllib.error.HTTPError as e:
        assert expect==e.code,(path,role,e.code,e.read()[:300])
        return None

def connector(name):
    return next(c for c in call('GET','connectors')['items'] if c['name']==name)
def register():
    feeds=call('GET','sources')
    feeds=feeds['items'] if isinstance(feeds,dict) else feeds
    return next(f for f in feeds if f['source']=='register')
def worker():
    # Due connectors only. Exit status is not the signal: failures are recorded on the connector.
    r=subprocess.run([exe,"connectors"],env=dict(os.environ),capture_output=True,text=True)
    assert r.returncode==0,r.stderr[:300]
    if r.stderr.strip():print('connectors:',r.stderr.strip()[:300])
def run_now(name):
    return call('POST',f"connectors/{connector(name)['id']}/run",'data',body={})

# 1. Permissions and validation. Data operators may run connectors but not change them.
call('POST','connectors','data',{'name':'drop-works','kind':'file_drop','endpoint':'works-test.csv','intervalMinutes':5},expect=403)
call('POST','connectors','pd',{'name':'Drop Works','kind':'file_drop','endpoint':'works-test.csv','intervalMinutes':5},expect=422)
call('POST','connectors','pd',{'name':'drop-works','kind':'file_drop','endpoint':'../works.csv','intervalMinutes':5},expect=422)
call('POST','connectors','pd',{'name':'drop-works','kind':'file_drop','endpoint':'works.exe','intervalMinutes':5},expect=422)
call('POST','connectors','pd',{'name':'drop-works','kind':'file_drop','endpoint':'works-test.csv','intervalMinutes':4},expect=422)
call('POST','connectors','pd',{'name':'feed-query','kind':'https_feed','endpoint':'https://feeds.example.org/register.csv?token=x','intervalMinutes':5},expect=422)
call('POST','connectors','pd',{'name':'feed-creds','kind':'https_feed','endpoint':'https://user:pw@feeds.example.org/register.csv','intervalMinutes':5},expect=422)
call('POST','connectors','pd',{'name':'db-view','kind':'postgres_view','intervalMinutes':5},expect=409)
call('POST','connectors','pd',{'name':'drop-works','kind':'file_drop','endpoint':'works-test.csv','intervalMinutes':5,'mappingKey':'no-such-profile'},expect=409)
created=call('POST','connectors','pd',{'name':'drop-works','kind':'file_drop','endpoint':'works-test.csv','intervalMinutes':5})
assert created['kind']=='file_drop' and created['enabled'] is True and created['version']==1,created
assert 'lastErrorCode' not in created and 'lastSuccessAt' not in created,created
call('POST','connectors','pd',{'name':'drop-works','kind':'file_drop','endpoint':'works-test.csv','intervalMinutes':5},expect=409)
assert call('GET','connectors')['total']>=1
print('PASS connector validation and permissions')

# 2. Missing file: recorded on the connector, and the register is NOT degraded.
drop.mkdir(exist_ok=True)
before=register()['state']
run_now('drop-works')
worker()
c=connector('drop-works')
assert c.get('lastErrorCode')=='FILE_MISSING' and 'lastSuccessAt' not in c,c
assert register()['state']==before,(before,register())
print('PASS missing file is recorded without degrading the register')

# 3. File present: applied through the register path, scheduled for the next interval.
(drop/'works-test.csv').write_bytes(good)
run_now('drop-works')
worker()
c=connector('drop-works')
assert 'lastErrorCode' not in c and c['lastSuccessAt'] and c['nextRunAt'],c
print('PASS watched file is applied and rescheduled')

# 4. Outage: an unreachable HTTPS-style feed degrades the register, like the single configured feed.
outage=call('POST','connectors','pd',{'name':'feed-outage','kind':'https_feed','endpoint':'https://127.0.0.1:9/register.csv','intervalMinutes':5})
worker()
assert connector('feed-outage')['lastErrorCode']=='FEED_UNAVAILABLE'
assert register()['state']=='degraded' and register().get('lastErrorCode')=='FEED_UNAVAILABLE',register()
call('POST',f"connectors/{outage['id']}/update",'pd',{'enabled':False},ver=outage['version'])
call('POST',f"connectors/{outage['id']}/run",'data',body={},expect=409)
print('PASS feed outage degrades the register and disabled connectors cannot run')

# 5. Rejected data puts the register in conflict. Restoring a valid file recovers it.
bad=good.decode().replace('KW-002','KW-001',1).encode()
(drop/'works-test.csv').write_bytes(bad)
run_now('drop-works')
worker()
assert connector('drop-works')['lastErrorCode']=='SOURCE_REJECTED'
assert register()['state']=='conflict',register()
(drop/'works-test.csv').write_bytes(good)
run_now('drop-works')
worker()
assert 'lastErrorCode' not in connector('drop-works') and register()['state'] not in ('conflict','degraded'),register()
print('PASS rejected watched file conflicts the register and a valid file recovers it')

# 6. Stale writes are refused and the connector keeps its current state.
call('POST',f"connectors/{created['id']}/update",'pd',{'intervalMinutes':60},ver=99,expect=412)
updated=call('POST',f"connectors/{created['id']}/update",'pd',{'intervalMinutes':60},ver=created['version'])
assert updated['intervalMinutes']==60 and updated['version']==2,updated
print('PASS connector update uses If-Match')
