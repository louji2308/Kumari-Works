"""Generate a local, searchable reference from validated synthetic calls. No network."""
from pathlib import Path
from html import escape as h
import csv,json,yaml
doc=yaml.safe_load(Path('api/openapi.yaml').read_text(encoding='utf-8'))
samples=json.loads(Path('examples/http.json').read_text(encoding='utf-8'))
routes=list(csv.DictReader(open('api/runtime.csv',encoding='utf-8')))
# Authentication is tested independently. Its example contains placeholders only.
samples['postAuthLogin'] = {
    'identity': 'enrolled officer', 'url': '/api/v1/auth/login',
    'request': {'username': '<username>', 'password': '<password>', 'code': '<six-digit code>'},
    'version': None, 'response': {'token': '<session>', 'expiresAt': '<expiry timestamp>'},
}
identity_routes = {route['operation_id'] for route in routes if route['path'].startswith(('/identity/', '/auth/enrollment/'))}
assert {route['operation_id'] for route in routes} == samples.keys() | identity_routes
page=['''<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Kumari Works · API desk</title>
<style>
*{box-sizing:border-box}body{font:16px/1.5 system-ui,sans-serif;color:#16364a;background:#f2f6f6;margin:0}
header{background:#113044;color:#eef8ff;padding:38px 0 30px}article,nav>div,header>div{max-width:1120px;padding:0 22px;margin:auto}
header b{font-size:12px;letter-spacing:2px;color:#95e2ce}h1{margin:5px 0 8px;line-height:1.2;letter-spacing:-1.6px;font-size:clamp(29px,4.5vw,49px)}p{max-width:80ch;margin:6px 0 10px}
nav{background:#e0ebed;padding:14px 0;position:sticky;top:0;z-index:2;border-bottom:1px solid #bfd2d6}
nav>div{display:flex;gap:8px;align-items:center;flex-wrap:wrap}input,select{border:1px solid #a3bfc3;border-radius:6px;padding:11px;color:inherit;font:inherit;min-width:0;background:white}input{flex:1 1 240px}
#n{font-size:14px;color:#0c6559;font-weight:700;min-width:70px}article{padding-bottom:72px}
details{border:1px solid #d2e0e3;border-radius:9px;margin:10px 0;background:white;scroll-margin-top:100px}
details[open]{border-color:#168475}summary{padding:16px;cursor:pointer;overflow-wrap:anywhere}
summary small{display:block;color:#516b7d;font-size:14px;margin:7px 0 0 1.6em}summary code{font-size:15px;font-weight:bold}
strong{background:#dff6ed;color:#0a6252;padding:4px 7px;margin-right:10px;display:inline-block;border-radius:5px;font-size:12px}
strong.POST{color:#754819;background:#fff2cd}strong.PUT{color:#51388b;background:#f2eafa}
section{padding:0 19px 16px}h2{font-size:20px;margin:26px 0 12px}h3{font-size:15px;color:#146354;margin:14px 0 6px}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,370px),1fr));gap:12px}
pre{background:#113044;color:#edf9ff;white-space:pre-wrap;overflow-wrap:anywhere;padding:14px;font:13px/1.58 ui-monospace,monospace;max-height:480px;overflow:auto;border-radius:7px;margin:0}
code{overflow-wrap:anywhere}section div{min-width:0}section p{font-size:14px;max-width:100%}
@media(max-width:550px){nav{position:static}summary code{font-size:13px}select{flex:1;font-size:13px}}
</style>
<header><div><b>KKH-35 &nbsp; / &nbsp; BACKEND &nbsp; 0.2</b><h1>Kumari Works API desk</h1>
<p>Examples use synthetic data or placeholders. The page works offline and sends no requests.</p>
<p>Use your own IDs and session token. Reuse the same UUID and body for a retry. All dates and versions below belong to one test run.</p></div></header>
<nav><div><input id="q" type="search" placeholder="Find a route, role, permission or action" aria-label="Search">
<select id="method" aria-label="HTTP method"><option value="">All methods</option><option>GET</option><option>POST</option><option>PUT</option></select>
<select id="scope" aria-label="Mode"><option value="">All profiles</option><option value="all">Pilot + test</option><option value="operational">Test workflow</option><option value="test">Test controls</option></select>
<span id="n" aria-live="polite"></span></div></nav>
<article><h2>Endpoint reference</h2>
<p>Start with <code>GET /me</code>, <code>GET /dashboard</code> and <code>GET /works</code>. Open any row to see its permission, headers, parameters and sample payload. Check <code>api/openapi.yaml</code> for field constraints.</p>''']
def show(x):return h(json.dumps(x,indent=2,ensure_ascii=False))
for row in routes:
    op=row['operation_id']
    s=samples.get(op, {'identity': 'identity administrator' if row['permission']=='identity_admin' else 'invited officer',
                       'url': '/api/v1'+row['path'], 'request': None, 'version': '<account version>', 'response': None})
    m=row['method']
    x=doc['paths'][row['path']][m.lower()]
    profile={'all':'Pilot + test','operational':'Test workflow','test':'Test controls'}[row['mode']]
    query=', '.join(p['name'] for p in x['parameters'] if p['in']=='query')
    hdr=[m+' '+s['url']]
    if row['permission'] != 'public':
        hdr.append('Authorization: Bearer <session>')
    if any(p['name']=='Idempotency-Key' for p in x['parameters']):
        hdr.append('Idempotency-Key: <stable UUID>')
    if m!='GET':
        hdr.append('Content-Type: '+('application/json' if m=='POST' else 'application/octet-stream'))
    if row['if_match']=='True':
        assert s['version']
        hdr.append('If-Match: "'+str(s['version'])+'"')
    summary=h(row['purpose'])
    ident=h(s['identity'])
    page.append(f'''<details id="{op}" data-m="{m}" data-mode="{row['mode']}"><summary><strong class="{m}">{m}</strong><code>{h(row['path'])}</code><small>{summary} · {profile} · {row["permission"]} · {ident}</small></summary>
    <section><p>Operation <code>{op}</code> &nbsp; / &nbsp; Example identity <b>{ident}</b> &nbsp; / &nbsp; Required grant <b>{row['permission']}</b></p>
    <p>Query parameters &nbsp; {h(query) if query else 'None declared'}</p>
    <pre>{h(chr(10).join(hdr))}</pre><div class="grid"><div><h3>Request body</h3><pre>{show(s['request']) if s['request'] is not None else ('See OpenAPI schema' if op in identity_routes and m != 'GET' else 'No body')}</pre></div>
    <div><h3>Response &nbsp; {row['status']}</h3><pre>{show(s['response']) if op not in identity_routes else 'See OpenAPI schema'}</pre></div></div></section></details>''')
page.append('''</article><script>
const byId=id=>document.getElementById(id), cards=[...document.querySelectorAll("details")];
function filter(){
let n=0;
for(const el of cards){el.hidden=!(el.querySelector("summary").textContent+" "+el.id).toLowerCase().includes(byId("q").value.toLowerCase().trim())||!!(byId("method").value&&byId("method").value!==el.dataset.m)||!!(byId("scope").value&&byId("scope").value!==el.dataset.mode);if(!el.hidden)n++}
byId("n").textContent=n+" of "+cards.length;
}
for (const tag of ["q","method","scope"]) byId(tag).addEventListener("input",filter);
filter(); const start=byId(location.hash.slice(1)); if(start&&start.tagName==="DETAILS"){start.open=true;start.scrollIntoView()}
</script></html>''')
Path('docs/Kumari-Works-API-Desk.html').write_text('\n'.join(page),encoding='utf8')
