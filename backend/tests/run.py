"""Compile, initialize a NEW test database, exercise API, worker and negative cases."""
import argparse,os,pathlib,subprocess,tempfile,sys,time,urllib.request,json,shutil,base64,secrets
root=pathlib.Path(__file__).resolve().parents[1]
os.chdir(root)
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--ui', action='store_true', help='Run the browser application journeys on a fresh database')
parser.add_argument('--pilot', action='store_true', help='Run the identity browser journey on a fresh HTTPS pilot')
args = parser.parse_args()
if args.pilot and args.ui:
    parser.error('Use a separate disposable database for each profile')
env=dict(os.environ)
if (args.ui or args.pilot) and not env.get('KW_BROWSER'):
    parser.error('Set KW_BROWSER to the path to Chromium before running --ui or --pilot')
if not env.get('KW_TEST_DATABASE_URL'):sys.exit('Set KW_TEST_DATABASE_URL to a new empty disposable database.')
env.update(KW_MODE='test',KW_ORIGIN='http://127.0.0.1:18086',KW_SOURCE_TOKEN='',DATABASE_URL=env['KW_TEST_DATABASE_URL'],KW_LISTEN='127.0.0.1:18085',KW_URL='http://127.0.0.1:18085',KW_SOURCE_URL='',KW_SOURCE_FILE='examples/works.csv')
if args.ui:
    env['KW_ORIGIN'] = 'http://localhost:5173'
# Fresh per run and never printed. It seals TOTP secrets for the disposable database only.
env['KW_SECRET_KEY']=base64.b64encode(secrets.token_bytes(32)).decode()
def run(*args,**kw):subprocess.run(args,env=env,check=True,**kw)
with tempfile.TemporaryDirectory() as tmp:
    exe=str(pathlib.Path(tmp)/('kw.exe' if os.name=='nt' else 'kw'))
    run('go','build','-buildvcs=false','-o',exe,'./cmd/kw')
    if args.pilot:
        import pilot_identity
        env.update(KW_MODE='pilot', KW_ORIGIN=pilot_identity.ORIGIN, KW_SOURCE_FILE='',
                   KW_LISTEN='127.0.0.1:18087', KW_URL='http://127.0.0.1:18087')
        pilot_identity.run(exe, env, tmp)
        sys.exit(0)
    env['KW_KEYS']=str(pathlib.Path(tmp)/'tokens.json')
    # The watched folder for file_drop connectors. Temporary, and removed with the run.
    env['KW_SOURCE_DIR']=str(pathlib.Path(tmp)/'drop')
    with open(env['KW_KEYS'],'w') as f:run(exe,'init',stdout=f)
    if not json.load(open(env['KW_KEYS'])):sys.exit('No test credentials created. Test database must be fresh.')
    run(exe,'sync')
    api=subprocess.Popen([exe,'api'],env=env)
    try:
        for _ in range(80):
            if api.poll()!=None:raise RuntimeError('API exited')
            try:
                urllib.request.urlopen(env['KW_URL']+'/healthz',timeout=.5).read();break
            except OSError:time.sleep(.1)
        else:raise RuntimeError('API failed to start')
        if args.ui:
            import web
            web.run(exe, env, api)
            sys.exit(0)
        if shutil.which('node'):
            run('node','scripts/snapshot.mjs',input=json.load(open(env['KW_KEYS']))['pd'].encode(),stdout=subprocess.DEVNULL)
            print('PASS JavaScript register snapshot')
        if env.get('KW_BROWSER'):run(sys.executable,'tests/browser.py')
        run(sys.executable,'tests/journey.py')
        run(sys.executable,'tests/scope.py')
        run(sys.executable,'tests/auth.py',exe)
        run(sys.executable,'tests/identity.py',exe)
        run(sys.executable,'tests/recovery.py',exe)
        run(sys.executable,'tests/connectors.py',exe)
        # A revoked test identity can receive a new credential without resetting the DB.
        t=subprocess.check_output([exe,'rotate','vp'],env=env,text=True).strip()
        r=urllib.request.Request(env['KW_URL']+'/api/v1/me', headers={'Authorization':'Bearer '+t})
        assert json.load(urllib.request.urlopen(r))['displayName']=='Local vp'
        print('PASS credential rotation after logout')
        if shutil.which('node'):run('node','tests/client.mjs')
    finally:
        if api.poll() is None:
            api.terminate();api.wait(timeout=12)
