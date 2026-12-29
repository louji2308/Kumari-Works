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
        self.send_response(200);self.end_headers()
        self.wfile.write(raw if self.path=='/ok' else b'bad headers\n1')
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
    httpd.shutdown()
print("PASS failed source, restart, HTTP snapshot replay and no loss")
