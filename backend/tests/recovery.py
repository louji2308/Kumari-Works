"""Run immediately after the test journey, with the API still running."""
import subprocess,os,pathlib,urllib.error,urllib.request,json,uuid,sys,threading,http.server
tokens=json.load(open(os.environ["KW_KEYS"]))
base=os.environ.get("KW_URL","http://127.0.0.1:8080")+"/api/v1/"
def get(path):
    return json.load(urllib.request.urlopen(urllib.request.Request(base+path,headers={"Authorization":"Bearer "+tokens['data']})))
def sync(src,ok):
    env=dict(os.environ,KW_SOURCE_URL=src)
    r=subprocess.run([sys.argv[1],"sync"],env=env,capture_output=True)
    assert (r.returncode==0)==ok,r.stderr[:200]
lines=pathlib.Path("examples/works.csv").read_bytes().decode().splitlines()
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
fresh=lines[0]+'\n'+lines[1].replace('KW-001','KW-RESTORE')+'\n'
# The register already holds KW-001 at revision 4 (tests/journey.py verification block), with the same values as
# the file. Serve that revision, because an older revision of the same work is rejected as a regression.
raw=('\n'.join([lines[0],lines[1].replace(',1,AG1,',',4,AG1,')]+lines[2:])+'\n').encode()
# Totals depend on earlier journey steps (KW-001 can be eligible after a fresh revision), so assert the change this test makes.
before=get('dashboard')
assert batch(fresh)['changed']==1
VALUE=37500000
assert get('dashboard')['unbilledPaise']==before['unbilledPaise']+VALUE
# A row that cannot be stored exactly rejects the whole batch and names its line. The register does not change.
bad=lines[:4]+[lines[4].replace(',160,0,0,90000,',',160.25,0,0,1,')]+lines[5:]
try:
    batch('\n'.join(bad)+'\n')
    raise AssertionError('batch with a fractional paise row was accepted')
except urllib.error.HTTPError as e:
    problem=json.load(e)
    assert e.code==422 and problem['detail']=='Row 5: Amount needs review for precision or range',problem
    assert 'Canal bund' not in json.dumps(problem)
assert get('dashboard')['unbilledPaise']==before['unbilledPaise']+VALUE
print('PASS a rejected row is named by its line and the batch changes nothing')
with http.server.HTTPServer(('127.0.0.1',0),Source) as httpd:
    threading.Thread(target=httpd.serve_forever,daemon=True).start()
    src='http://127.0.0.1:'+str(httpd.server_port)
    n=get("works")["total"]
    sync(src+'/fail',False)
    assert get("dashboard")['eligibleUnbilled']==0
    assert get("works")["total"]==n
    sync(src+'/ok',True)
    assert get("works")["total"]==n
    assert get('dashboard')['unbilledPaise']==before['unbilledPaise']+VALUE
    sync(src+'/ok',True)
    assert get("works")["total"]==n and get('dashboard')['eligibleUnbilled']==before['eligibleUnbilled']+1
    # Outage: the register is degraded, not conflicted. The last good snapshot gives provisional value,
    # reported apart from confirmed value, and the cursor does not move.
    feed_before=feed('register')
    sync(src+'/fail',False)
    during=feed('register')
    assert during['state']=='degraded',during
    assert during.get('cursor')==feed_before.get('cursor') and during.get('completeThrough')==feed_before.get('completeThrough')
    dash=get('dashboard')
    assert dash['eligibleUnbilled']==0 and dash['unbilledPaise']==0
    assert dash['provisionalWorks']==before['eligibleUnbilled']+1 and dash['provisionalUnbilledPaise']==before['unbilledPaise']+VALUE,dash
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

# Reviewed imports, followed by a scheduled replay of the previously accepted fixture.
def stage(record):
    import hashlib
    data = json.dumps(record).encode()
    artifact = post('artifacts', dict(kind='import', fileName='works.json', mime='application/json',
                                      bytes=len(data), sha256=hashlib.sha256(data).hexdigest()))
    request = urllib.request.Request(base+'artifacts/'+artifact['id']+'/content', method='PUT', data=data,
        headers={'Authorization':'Bearer '+tokens['data'], 'Content-Type':'application/octet-stream',
                 'Idempotency-Key':str(uuid.uuid4())})
    with urllib.request.urlopen(request) as response:
        assert response.status == 202
    job = post('imports', dict(sourceId=feed('register')['sourceId'], artifactId=artifact['id'],
                               mappingVersion='kw.csv.v1', format='normalized_json'))
    return get('imports/'+job['resourceIds'][0])

def publish(preview, digest, expected):
    request = urllib.request.Request(base+'imports/'+preview['id']+'/commit',
        data=json.dumps(dict(checksum=digest)).encode(),
        headers={'Authorization':'Bearer '+tokens['pd'], 'Content-Type':'application/json',
                 'If-Match':'"'+str(preview['version'])+'"', 'Idempotency-Key':str(uuid.uuid4())})
    try:
        with urllib.request.urlopen(request) as response:
            assert response.status == expected
    except urllib.error.HTTPError as error:
        assert error.code == expected, error.code

record = dict(zip(lines[0].split(','), lines[2].split(',')))
record.update(revision=2, name='Reviewed library')
missing = stage(dict(record, capQty=None))
assert missing['state'] == 'incomplete' and missing['invalidRows'] == 1
assert get('imports/'+missing['id']+'/issues')['items'][0]['column'] == 'capQty'
publish(missing, missing['checksum'], 409)
invalid = stage([record, record])
assert invalid['state'] == 'rejected' and invalid['invalidRows'] == 1
publish(invalid, invalid['checksum'], 409)
preview = stage(record)
assert preview['state'] == 'preview' and preview['previewRows'][0]['code'] == 'KW-002'
assert any(row['id'] == preview['id'] for row in get('imports')['items'])
publish(preview, '0'*64, 409)
publish(preview, preview['checksum'], 202)
assert stage(record)['state'] == 'committed'
sync('', True)
assert feed('register')['state'] not in ('conflict', 'degraded')
assert get('works?q=KW-002')['items'][0]['name'] == 'Reviewed library'
print('PASS reviewed JSON import, missing data, duplicate detection, checksum, replay and worker refresh')
