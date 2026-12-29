"""Optional loopback test for the real JS adapter. Set KW_BROWSER to a Chromium executable."""
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from pathlib import Path
from playwright.sync_api import sync_playwright
import os,threading,json
class Host(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path not in ('/','/client.mjs'):
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header("Content-Type","text/html" if self.path=='/' else "text/javascript")
        self.end_headers()
        self.wfile.write(b'<!DOCTYPE html><title>Local integration</title>' if self.path=='/' else Path('integration/client.mjs').read_bytes())
    def log_message(self,*args):pass
with ThreadingHTTPServer(('127.0.0.1',18086),Host) as srv, sync_playwright() as p:
    threading.Thread(target=srv.serve_forever,daemon=True).start()
    b=p.chromium.launch(executable_path=os.environ['KW_BROWSER'],headless=True)
    try:
        page=b.new_page()
        page.goto(os.environ['KW_ORIGIN'])
        token=json.load(open(os.environ['KW_KEYS']))['pd']
        values=page.evaluate('''async ([base,key])=>{
            const {kumari} = await import('/client.mjs')
            const api = kumari(base,()=>key)
            const d=await api.request('dashboard')
            const w=(await api.request('works?q=KW-001')).items[0]
            const r=await api.request('eligibility/preview',{body:{workIds:[w.id]},key:crypto.randomUUID()})
            return [d.works,d.unbilledPaise,r[0].grossPaise]
        }''',[os.environ['KW_URL'],token])
        assert values==[8,37500000,37500000],values
        print('PASS browser CORS, JS reads and eligibility preview')
    finally:
        b.close()
        srv.shutdown()
