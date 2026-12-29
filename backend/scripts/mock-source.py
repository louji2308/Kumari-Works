"""Loopback-only synthetic CSV adapter. No access to TNRD."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from argparse import ArgumentParser
cli=ArgumentParser(description=__doc__)
cli.add_argument('csv',type=Path,nargs='?',default=Path("examples/works.csv"))
cli.add_argument('--port',type=int,default=8090)
args=cli.parse_args()
class Snapshot(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path!='/snapshot.csv':
            self.send_error(404)
            return
        try:raw=args.csv.read_bytes()
        except OSError:
            self.send_error(503)
            return
        self.send_response(200)
        self.send_header("Content-Type","text/csv; charset=utf-8")
        self.send_header("Content-Length",str(len(raw)))
        self.send_header("Cache-Control","no-store")
        self.end_headers()
        self.wfile.write(raw)
with ThreadingHTTPServer(('127.0.0.1',args.port), Snapshot) as httpd:
    print('Local synthetic feed at http://127.0.0.1:%s/snapshot.csv' % args.port,flush=True)
    try:httpd.serve_forever()
    except KeyboardInterrupt:pass
