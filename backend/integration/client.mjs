// Plain JS for browser and Capacitor. Inject a session provider. Never ship a token.
export function kumari(base, tokenProvider) {
  const api = new URL(base.replace(/\/+$/, '')+'/api/v1/');
  if (api.protocol !== 'https:' && !['localhost','127.0.0.1','[::1]'].includes(api.hostname)) throw Error('HTTPS required outside localhost');
  async function request(path,{body,method=body===undefined?'GET':'POST',key,version,signal}={}) {
    const target=new URL(path,api);
    if(target.origin!==api.origin||!target.pathname.startsWith(api.pathname))throw Error('Untrusted path');
    const publicAuth=method==='POST' && ['auth/login','auth/enrollment/start','auth/enrollment/complete']
      .some(route => target.pathname===api.pathname+route);
    const headers=publicAuth ? {} : {Authorization:'Bearer '+await tokenProvider()};
    if(method!=='GET'){
      if(!publicAuth){
        if(!key)throw Error('Pass a stable request UUID');
        headers['Idempotency-Key']=key;
      }
      headers['Content-Type']='application/json';
    }
    if(version!==undefined)headers['If-Match']='"'+version+'"';
    const r=await fetch(target,{headers,method,body:JSON.stringify(body),signal,redirect:'error',cache:'no-store'});
    const data=r.headers.get('content-type')?.includes('json') ? await r.json():await r.arrayBuffer();
    if(!r.ok)throw Object.assign(Error(data.detail||r.statusText),{status:r.status,code:data.code,requestId:data.requestId});
    return data;
  }
  async function changes(cursor,commitPage) {
    for(;;) {
      const page=await request('mobile/changes?since='+cursor);
      await commitPage(page.changes,page.cursor); // one local SQLite transaction
      cursor=page.cursor;
      if(!page.hasMore)return cursor;
    }
  }
  async function upload(id,blob,keyForOffset) {
    const path='artifacts/'+encodeURIComponent(id);
    let state=await request(path);
    while(state.receivedBytes<blob.size) {
      const offset=state.receivedBytes;
      const bytes=new Uint8Array(await blob.slice(offset,offset+256*1024).arrayBuffer());
      let s='';
      for(let i=0;i<bytes.length;i+=8192)s+=String.fromCharCode(...bytes.subarray(i,i+8192));
      state=await request(path+'/chunks',{body:{offset,data:btoa(s)},key:await keyForOffset(id,offset)});
      if(state.receivedBytes<=offset)throw Error('Upload did not advance');
    }
    return state;
  }
  return {request,changes,upload};
}
