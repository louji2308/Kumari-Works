import {kumari} from '../integration/client.mjs';
import {readFileSync} from 'node:fs';
const token=process.env.KW_TOKEN||readFileSync(0,'utf8').trim();
if (!token) throw new Error('Pass a local read token via stdin or KW_TOKEN');
const c=kumari(process.env.KW_URL||'http://127.0.0.1:8080',()=>token);
const me=await c.request('me');
const d=await c.request('dashboard');
console.log(me.mode,me.displayName,d.works,'works',d.delayedWorks,'delayed',d.eligibleUnbilled,'eligible and unbilled');
let path='works', rows=[];
while (path) {
  const page=await c.request(path);
  for (const work of page.items) {
    const dec=(await c.request('works/'+work.id+'/eligibility')).items[0];
    rows.push({code:work.code,state:dec.state,qty:dec.lines[0].freeQty,
      gross:new Intl.NumberFormat('en-IN',{style:'currency',currency:'INR'}).format(dec.grossPaise/100),
      next:dec.nextAction});
  }
  path=page.nextCursor?'works?cursor='+encodeURIComponent(page.nextCursor):null;
}
console.table(rows);
