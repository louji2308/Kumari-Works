"""Run immediately after the test journey, with the API still running."""
import subprocess,os,pathlib,urllib.request,json,tempfile,uuid,sys,threading,http.server
tokens=json.load(open(os.environ["KW_KEYS"]))
base=os.environ.get("KW_URL","http://127.0.0.1:8080")+"/api/v1/"
def get(path):
    return json.load(urllib.request.urlopen(urllib.request.Request(base+path,headers={"Authorization":"Bearer "+tokens['data']})))
def sync(src,ok):
    env=dict(os.environ,KW_SOURCE_URL=src)
    r=subprocess.run([sys.argv[1],"sync"],env=env,capture_output=True)
    assert (r.returncode==0)==ok,r.stderr[:200]
raw=pathlib.Path("examples/works.csv").read_bytes()
class Source(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        # /fail is an outage (HTTP 503). /bad is a reachable feed with rejected data.
        if self.path=='/fail':
            self.send_response(503);self.end_headers();return
        self.send_response(200);self.end_headers()
        self.wfile.write(raw if self.path=='/ok' else b'bad headers\n1')
def post(path,body):
    req=urllib.request.Request(base+path,data=json.dumps(body).encode(),headers={'Content-Type':'application/json','Authorization':'Bearer '+tokens['data'],'Idempotency-Key':str(uuid.uuid4())})
    return json.load(urllib.request.urlopen(req))
def feed(name):
    feeds=get('sources')
    feeds=feeds['items'] if isinstance(feeds,dict) else feeds
    return next(f for f in feeds if f['source']==name)
def batch(data):
    req=urllib.request.Request(base+'test/batch',data=json.dumps({'csv':data}).encode(),headers={'Content-Type':'application/json','Authorization':'Bearer '+tokens['data'],'Idempotency-Key':str(uuid.uuid4())})
    return json.load(urllib.request.urlopen(req))
lines=raw.decode().splitlines()
fresh=lines[0]+'\n'+lines[1].replace('KW-001','KW-RESTORE')+'\n'
assert batch(fresh)['changed']==1
assert get('dashboard')['unbilledPaise']==37500000
with http.server.HTTPServer(('127.0.0.1',0),Source) as httpd:
    threading.Thread(target=httpd.serve_forever,daemon=True).start()
    src='http://127.0.0.1:'+str(httpd.server_port)
    n=get("works")["total"]
    sync(src+'/fail',False)
    assert get("dashboard")['eligibleUnbilled']==0
    assert get("works")["total"]==n
    sync(src+'/ok',True)
    assert get("works")["total"]==n
    assert get('dashboard')['unbilledPaise']==37500000
    sync(src+'/ok',True)
    assert get("works")["total"]==n and get('dashboard')['eligibleUnbilled']==1
    # Outage: the register is degraded, not conflicted. The last good snapshot gives provisional value,
    # reported apart from confirmed value, and the cursor does not move.
    before=feed('register')
    sync(src+'/fail',False)
    during=feed('register')
    assert during['state']=='degraded',during
    assert during.get('cursor')==before.get('cursor') and during.get('completeThrough')==before.get('completeThrough')
    dash=get('dashboard')
    assert dash['eligibleUnbilled']==0 and dash['unbilledPaise']==0
    assert dash['provisionalWorks']==1 and dash['provisionalUnbilledPaise']==37500000,dash
    print('PASS outage degrades the register with provisional value kept apart')
    # Freshness expiry: the watermark is now outside the limit. Current eligibility is suppressed.
    post('test/clock',{'days':7})
    dash=get('dashboard')
    assert dash['eligibleUnbilled']==0 and dash['provisionalWorks']==0 and dash['unbilledPaise']==0,dash
    # Replaying the identical snapshot does not refresh the watermark.
    sync(src+'/ok',True)
    dash=get('dashboard')
    assert dash['eligibleUnbilled']==0 and dash['provisionalWorks']==0,dash
    print('PASS freshness expiry suppresses eligibility and replay does not renew it')
    # A newer revision with a fresh watermark restores eligibility.
    assert batch(fresh.replace(',1,AG1,',',2,AG1,'))['changed']==1
    dash=get('dashboard')
    assert dash['eligibleUnbilled']==1 and dash['provisionalWorks']==0,dash
    # Other works in the register still have old watermarks, so the feed reads stale. It is no longer degraded.
    assert feed('register')['state'] not in ('degraded','conflict')
    print('PASS recovery after a newer revision restores confirmed eligibility')
    # Rejected data is a conflict, not an outage. It suppresses eligibility at once, and a valid snapshot clears it.
    sync(src+'/bad',False)
    assert feed('register')['state']=='conflict' and get('dashboard')['eligibleUnbilled']==0
    sync(src+'/ok',True)
    assert feed('register')['state'] not in ('degraded','conflict') and get('dashboard')['eligibleUnbilled']==1
    print('PASS rejected data conflicts at once and a valid snapshot clears the conflict')
    httpd.shutdown()
print("PASS failed source, restart, HTTP snapshot replay and no loss")
