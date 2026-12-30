"""Optional convenience wrapper for tests. Requires native PostgreSQL binaries on PATH."""
import subprocess as sp,sys,os,secrets,pathlib,tempfile,socket,shutil
root=pathlib.Path(__file__).resolve().parents[1]
os.chdir(root)
with tempfile.TemporaryDirectory(prefix='kw-test-') as t:
    tmp=pathlib.Path(t)
    with socket.socket() as s:
        s.bind(('127.0.0.1',0));port=s.getsockname()[1]
    secret=secrets.token_hex(20)
    pw=tmp/'pw'
    pw.write_text(secret)
    data=str(tmp/'db')
    sp.run(['initdb','-D',data,'-U','kwtest','--pwfile='+str(pw),'-A','scram-sha-256'],check=True,stdout=sp.DEVNULL)
    url=f'postgres://kwtest:{secret}@127.0.0.1:{port}/postgres?sslmode=disable'
    env=dict(os.environ,KW_TEST_DATABASE_URL=url,PGPASSWORD=secret)
    sp.run(['pg_ctl','-D',data,'-o',f"-p {port} -h 127.0.0.1 -c unix_socket_directories='' ",'-l',str(tmp/'server.log'),'start'],check=True)
    try:
        sp.run([sys.executable,'tests/run.py',*sys.argv[1:]],env=env,check=True)
        if not {'--ui','--pilot'}.intersection(sys.argv[1:]):
            sp.run(['psql','-U','kwtest','-h','127.0.0.1','-p',str(port),'-d','postgres','-v','ON_ERROR_STOP=1','-f','db/check.sql'],env=env,check=True)
    finally:sp.run(['pg_ctl','-D',data,'stop','-m','fast'],check=True)
