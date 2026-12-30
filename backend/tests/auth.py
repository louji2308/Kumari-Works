"""Sign-in against the running API: enrolment, password and code checks, replay, logout and lockout.

Usage: python tests/auth.py <path-to-kw-binary>
Needs KW_URL, KW_MODE, DATABASE_URL and KW_SECRET_KEY, the same values the API uses.
Synthetic test officers only. Passwords are generated here and never printed.
"""
import base64,datetime,hashlib,hmac,json,os,secrets,struct,subprocess,sys,time,urllib.error,urllib.parse,urllib.request,uuid

exe=sys.argv[1]
base=os.environ.get("KW_URL","http://127.0.0.1:8080")+"/api/v1/"
env=dict(os.environ)

def totp(secret,step):
    mac=hmac.new(secret,struct.pack('>Q',step),hashlib.sha1).digest()
    o=mac[-1]&0x0f
    v=struct.unpack('>I',mac[o:o+4])[0]&0x7fffffff
    return '%06d'%(v%1000000)

def enrol(subject,username,password):
    r=subprocess.run([exe,'enroll',subject,username],input=(password+'\n').encode(),env=env,capture_output=True)
    assert r.returncode==0,r.stderr[:200]
    uri=r.stdout.decode().strip()
    q=urllib.parse.parse_qs(urllib.parse.urlparse(uri).query)
    secret=q['secret'][0]
    return base64.b32decode(secret+'='*(-len(secret)%8))

def call(method,path,body=None,token=None,key=None):
    headers={'Content-Type':'application/json'}
    if token:headers['Authorization']='Bearer '+token
    if key:headers['Idempotency-Key']=key
    data=None if body is None else json.dumps(body).encode()
    req=urllib.request.Request(base+path,data=data,method=method,headers=headers)
    try:
        with urllib.request.urlopen(req) as resp:return resp.status,json.load(resp)
    except urllib.error.HTTPError as e:
        raw=e.read()
        return e.code,(json.loads(raw) if raw else {})

def login(username,password,code):
    return call('POST','auth/login',dict(username=username,password=password,code=code))

PW_COL=secrets.token_urlsafe(18)
PW_VP=secrets.token_urlsafe(18)
col_secret=enrol('col','col.test',PW_COL)
vp_secret=enrol('vp','vp.test',PW_VP)
assert len(PW_COL)>=12

# Unknown user and wrong password get the same answer.
status,body=login('nobody.test',PW_COL,'000000')
assert status==401 and body['code']=='SIGN_IN',(status,body)
status,body=login('col.test','wrong-password-value',totp(col_secret,int(time.time())//30))
assert status==401 and body['code']=='SIGN_IN',(status,body)

# Right password with a wrong code is refused. The code is not used up.
current=int(time.time())//30
wrong='000000' if totp(col_secret,current)!='000000' else '111111'
status,body=login('col.test',PW_COL,wrong)
assert status==401 and body['code']=='SIGN_IN',(status,body)

# Right password and right code: a session that lasts about 30 days.
status,body=login('col.test',PW_COL,totp(col_secret,current))
assert status==200,(status,body)
token=body['token']
assert len(token)>=32
expires=datetime.datetime.fromisoformat(body['expiresAt'].replace('Z','+00:00'))
delta=expires-datetime.datetime.now(datetime.timezone.utc)
assert abs(delta-datetime.timedelta(days=30))<datetime.timedelta(hours=1),delta
status,me=call('GET','me',token=token)
assert status==200 and me['displayName']=='Local col',(status,me)
print('PASS sign-in issues a 30-day session')

# Rotate only the seeded identity, while a real login for the same role is active.
rotated = subprocess.check_output([exe, 'rotate', 'col'], env=env, text=True).strip()
assert call('GET', 'me', token=rotated)[0] == 200
assert call('GET', 'me', token=token)[0] == 200
with open(env['KW_KEYS']) as keys:
    assert call('GET', 'me', token=json.load(keys)['col'])[0] == 401
print('PASS credential rotation preserves interactive sessions')

# The same code cannot be used twice.
status,body=login('col.test',PW_COL,totp(col_secret,current))
assert status==401 and body['code']=='SIGN_IN',(status,body)
print('PASS authenticator code replay refused')

# Logout ends this session at once.
status,body=call('POST','session/logout',dict(confirm=True),token=token,key=str(uuid.uuid4()))
assert status==200,(status,body)
status,body=call('GET','me',token=token)
assert status==401,(status,body)
print('PASS logout ends the session')

# Five consecutive failures lock the account. A correct password is refused while locked.
for _ in range(5):
    status,body=login('vp.test','wrong-password-value',totp(vp_secret,int(time.time())//30))
    assert status==401 and body['code']=='SIGN_IN',(status,body)
status,body=login('vp.test',PW_VP,totp(vp_secret,int(time.time())//30))
assert status==429 and body['code']=='LOCKED',(status,body)
print('PASS five failures lock the account and a correct sign-in is refused')
print('PASS sign-in checks')
