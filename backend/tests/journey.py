"""Black-box, destructive synthetic journey against a freshly seeded TEST instance."""
import os,uuid,datetime,json,hashlib,base64,re,csv,urllib.request,urllib.error,concurrent.futures,pathlib
root=pathlib.Path(__file__).resolve().parents[1]
tokens=json.load(open(os.environ['KW_KEYS']))
url=os.environ.get('KW_URL','http://127.0.0.1:8080')+'/api/v1/'
ops=list(csv.DictReader(open(root/'api/runtime.csv')))
seen=set();negative=[];examples={}
def uid():return str(uuid.uuid4())
def call(path,role='pd',body=None,ver=None,key=None,expect=0):
    method='GET' if body is None else 'PUT' if isinstance(body,bytes) else 'POST'
    headers={'Authorization':'Bearer '+tokens[role],'Content-Type':'application/octet-stream' if method=='PUT' else 'application/json','Idempotency-Key':key or uid()}
    if ver: headers['If-Match']=f'"{ver}"'
    raw=body if method!='POST' else json.dumps(body).encode()
    try:
        with urllib.request.urlopen(urllib.request.Request(url+path,data=raw,headers=headers,method=method),timeout=20) as res:
            data=res.read()
            op=next(o for o in ops if o['method']==method and re.fullmatch(re.sub(r'{\w+}',r'[^/]+',o['path']),'/'+path.split('?')[0]))
            assert int(op['status'])==res.status
            assert not expect or expect==-409,('unexpected success',path,expect)
            seen.add((method,op['path']))
            if os.getenv('KW_RECORD_EXAMPLES'):
                # No headers, passwords, or real data. Run only with the synthetic fixtures.
                req_body='<binary upload>' if isinstance(body,bytes) else body
                reply='<binary download>' if res.headers['Content-Type']=='application/octet-stream' else json.loads(data)
                examples.setdefault(op['operation_id'],dict(identity=role,url='/api/v1/'+path,request=req_body,version=ver,response=reply))
            return data if res.headers['Content-Type']=='application/octet-stream' else json.loads(data)
    except urllib.error.HTTPError as e:
        if e.code==abs(expect):negative.append((path,e.code));return None
        raise AssertionError((path,role,e.code,e.read()[:500])) from None
def now(days=0):return (datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(days=days)).isoformat()
def ass(role):return call('me',role)['assignmentIds'][0]
act={'reasonCode':'test','note':'Test journey'}
def post(path,role='pd',body=act,ver=None,**kw):return call(path,role,body,ver,**kw)
assert call('me')['mode']=='test'
call('catalog')
call('payments','ae',expect=403)
works=call('works')['items'];assert len(works)==8
summary = call('dashboard')
assert summary['unbilledPaise']==37500000
assert len(summary['progress']) == summary['works']
assert sum(row['physical'] for row in summary['progress']) == 2
assert sum(row['measured'] for row in summary['progress']) == 6
assert sum(row['verified'] for row in summary['progress']) == 4
assert {row['code'] for row in call('dashboard', 'ae-pipe')['progress']} == {'KW-001', 'KW-007'}
def progress():
    return next(row for row in call('dashboard')['progress'] if row['code']=='KW-001')
assert not progress()['submitted']
call('imports')
print('PASS scoped progress counts and import queue')
w=works[0]['id'];prefix='works/'+w+'/'
for child in ['','agreements','eligibility','measurements','tasks','history','claims','evidence']:call(prefix+child if child else prefix[:-1])
source=call('sources','data')[0]['sourceId']
call('assignments');call('assignments/'+ass('prep'))
post(prefix+'evaluations','data',{'reason':'test'})
assert post('eligibility/preview','pd',{'workIds':[w]})[0]['grossPaise']==37500000
def draft():
    dec=call(prefix+'eligibility')['items'][0]
    return {'decisionIds':[dec['id']],'billType':'part','lines':[{'lotId':dec['lines'][0]['lotId'],'qty':'200'}],'payeeRef':'DEMO-1','evidenceIds':[]}
payload=draft()
with concurrent.futures.ThreadPoolExecutor(2) as ex: attempts=list(ex.map(lambda _:post('claims','prep',payload,expect=-409),range(2)))
assert sum(x is not None for x in attempts)==1
first=next(x for x in attempts if x)
post('claims/'+first['id']+'/cancel','prep',act,1)
assert call('dashboard')['unbilledPaise']==37500000
print('PASS two competing requests and cancellation')
blob=b'%PDF-1.4\n%Synthetic QA marker\n%%EOF'
def upload(raw,purpose,who,chunks):
    a=post('artifacts',who,{'kind':purpose,'fileName':'input','mime':'application/pdf' if purpose!='import' else 'text/csv','bytes':len(raw),'sha256':hashlib.sha256(raw).hexdigest(),'workId':w})
    path='artifacts/'+a['id']
    if chunks:
        def part(offset,data):return dict(offset=offset,data=base64.b64encode(data).decode())
        post(path+'/chunks',who,part(0,raw[:5]))
        post(path+'/chunks',who,part(0,raw[:5]),expect=409)
        assert call(path,who)['receivedBytes']==5
        post(path+'/chunks',who,part(5,raw[5:]))
    else:call(path+'/content',who,raw)
    post(path+'/download',who,{'purpose':'test'})
    assert call(path+'/content',who)==raw
    return a['id']
art=upload(blob,'evidence','ae',True)
ev=post('evidence','ae',dict(workId=w,artifactId=art,kind='inspection',capture=dict(latitude=8.1,longitude=77.5,accuracyM=5,capturedAt=now())))
eid=ev['id'];call('evidence/'+eid)
post('evidence/'+eid+'/review','qc',{'accept':True,'reason':'checked'},1)
proof={'evidenceIds':[eid]}
post('evidence/requests','qc',dict(items=[dict(workId=works[2]['id'],reportRef='QC-31')],message='send QC'))
entry=dict(workId=w,itemId=call(prefix+'agreements')['items'][0]['items'][0]['itemId'],bookRef='MB1',page='7',fromQty='0',toQty='800',unit='m',measuredAt=now(),**proof)
m=post('measurements','ae',entry)
post('measurements/'+m['id']+'/check','aee',dict(accept=True,reason='confirmed',**proof),1)
print('PASS resumable upload, QC, measurement')
def task(c):return call('tasks?claimId='+c)['items'][0]
def inspect(c):
    t=task(c)
    post('tasks/'+t['id']+'/inspect','aee',dict(visitAt=now(),accepted=True,remarks='verified',**proof),t['version'])
def do_claim(reject):
    d=draft();key=uid();claim=post('claims','prep',d,key=key)
    assert claim==post('claims','prep',d,key=key)
    post('claims','prep',dict(d,payeeRef='different'),key=key,expect=409)
    c=claim['id'];path='claims/'+c;tp='tasks/'+task(c)['id']
    post(tp+'/notes','prep',act,1)
    post(tp+'/hold','prep',dict(act,reviewAt=now(2)),2)
    post(tp+'/resume','prep',act,3)
    post(tp+'/dispatch','prep',dict(destinationAssignmentId=ass('alternate'),reason='new charge'),4)
    post(tp+'/acknowledge','alternate',act,5)
    post(tp+'/transfer','pd',dict(assignmentId=ass('prep'),orderRef='local',reason='restore'),6)
    post(path+'/submit','prep',act,55,expect=412)
    post(path+'/submit','prep',act,1)
    inspect(c)
    if not reject:
        post('tasks/'+task(c)['id']+'/return','review',dict(revision=1,defects=[dict(field='page',reason='wrong')]),1)
        post(path+'/revise','prep',dict(d,**proof),3)
        post(path+'/submit','prep',act,4)
        inspect(c)
    post('tasks/'+task(c)['id']+'/scrutinise','review',dict(revision=1 if reject else 2,**proof),1)
    if reject:post(path+'/reject','bdo',act,2);return
    post(path+'/approve','bdo',dict(taskId=task(c)['id'],reason='approved',**proof),5)
    call(path);call(path+'/history');call('claims')
    return c
do_claim(True)
c=do_claim(False)
print('PASS custody, rejection, corrective loop and approval')
cp='claims/'+c+'/'
def money(kind,amount,orig=None):
    b=dict(claimId=c,kind=kind,reference=uid(),amountPaise=amount)
    if orig:b['originalId']=orig
    event=post('test/events','data',b)['resourceIds'][0]
    s=call(cp+'settlement','acc')
    post('payments/'+s['id']+'/matches','acc',dict(eventId=event,amountPaise=amount,reason='test',evidenceId=eid),s['version'])
    return event
assert progress()['approved'] and progress()['submitted']
money('credit',20000000)
assert not progress()['paid']
credit=money('credit',5000000)
assert call(cp+'receipt','acc')['balancePaise']==0
assert progress()['paid']
money('reversal',5000000,credit)
assert progress()['approved'] and not progress()['paid']
assert call(cp+'settlement','acc')['outstandingPaise']==5000000
assert call('dashboard')['unbilledPaise']==12500000
call(cp+'transactions');call('payments/unmatched','acc');call('payments')
print('PASS credits, reversal and preserved coverage')
if os.environ.get('KW_BROWSER'):
    from district import district
    district(tokens, c)
    assert call(cp+'settlement','acc')['outstandingPaise']==5000000
    assert call('dashboard')['unbilledPaise']==12500000
checks=call('tasks?stage=check')['items']
plan=post('visits/preview','aee',dict(taskIds=[t['id'] for t in checks],assignmentIds=[ass('aee')],availability=dict(start=now(1),end=now(2)),unavailableWorkIds=[],depotRef='office',hypotheticalReportIds=[]))
assert len(plan['visits'])==2
path='visits/'+plan['id'];call(path,'aee');post(path+'/publish','aee',act,1)
scenario=post('interventions/preview','pd',dict(taskIds=[checks[0]['id']],resolveBlockerCodes=['verification_pending'],horizonHours=72))
call('interventions/'+scenario['id'])
follow=post('tasks/follow-ups','pd',dict(workId=w,assignmentId=ass('pd'),dueAt=now(1),note='Review',impactId=scenario['id']))
tp='tasks/'+follow['id'];call(tp)
post(tp+'/reminders','pd',act,1)
post(tp+'/escalations','pd',dict(assignmentId=ass('pd'),reasonCode='DELAY',note='review'),2)
a=next(x for x in call('alerts')['items'] if x['recipientAssignmentId']==ass('pd'))
ap='alerts/'+a['id']
post(ap+'/acknowledge','pd',dict(expectedResolution=now(2),note='review'),1)
post(ap+'/resolve','pd',act,2)
post(tp+'/resolve','pd',act,3)
dev=post('mobile/devices','ae',dict(installation=uid(),pushToken='test-registration'))
assert call('mobile/changes?since=0','ae')['changes']
post('mobile/devices/'+dev['id']+'/revoke','ae')
print('PASS visits, interventions, referrals and mobile')
csvdata=(root/'examples/works.csv').read_text()
assert post('test/batch','data',dict(csv=csvdata))['changed']==0
new=(csvdata.splitlines()[0]+'\n'+csvdata.splitlines()[1].replace('KW-001','KW-009')+'\n').encode()
artifact=upload(new,'import','data',False)
j=post('imports','data',dict(sourceId=source,artifactId=artifact,mappingVersion='kw.csv.v1',format='csv'))
imp='imports/'+j['resourceIds'][0]
preview=call(imp,'pd');call(imp+'/issues','data')
assert call('artifacts/'+artifact+'/content','pd')==new
call('artifacts/'+artifact+'/content','ae',expect=404)
post(imp+'/commit','pd',dict(checksum=preview['checksum']),1)
assert call('works')['total']==9
call('audit');job=post('exports','pd',dict(kind='works',format='csv',filters={}))
call('jobs/'+job['id'])
acting=post('assignments','pd',dict(officerId=call('me','prep')['officerId'],role='prep',blockIds=[],schemes=[],startsAt=now(),endsAt=now(2),orderRef='A1',acting=True))
post('assignments/'+acting['id']+'/revoke','pd',act,1)
cal=post('calendars','pd',dict(name='Sample',timezone='Asia/Kolkata',weekdays=[1,2,3,4,5],opens='09:00',closes='17:00',holidays=[],orderRef='TEST'))
call('calendars');call('calendars/'+cal['id'])
doc=upload(blob,'policy','data',False)
rule=post('rules','data',dict(scheme='PIPE',estimateFromPaise=0,basis='running',billType='part',effectiveFrom='2020-01-01',sourceArtifactId=doc,milestones=[dict(trigger='progress_bps',value='9000',clauseRef='4.1')],route=[dict(stage='draft',role='prep',requiredEvidence=[],targetMinutes=120,calendarId=cal['id'],escalateTo=['pd'],thresholdMinutes=[120])],transitionPolicy='pin'))
call('rules');rp='rules/'+rule['id'];call(rp)
assert call('artifacts/'+doc+'/content','pd')==blob
post(rp+'/review','pd',dict(decision='publish',reason='checked',testRunRef='R1'),1)
assert call(prefix+'eligibility')['items'][0]['state']=='not_due'
post(rp+'/review','pd',dict(decision='retire',reason='end',testRunRef='R2'),2)
assert call(prefix+'eligibility')['items'][0]['grossPaise']==12500000
def extra(r,qc):
    a=csvdata.splitlines()[1].split(',');a[0]='KW-CONFLICT';a[14]=qc;a[17]=str(r)
    return csvdata.splitlines()[0]+'\n'+','.join(a)+'\n'
post('test/batch','data',dict(csv=extra(1,'rejected')))
issue=call('conflicts','data')['items'][0]
ip='conflicts/'+issue['id'];call(ip,'data')
post('test/batch','data',dict(csv=extra(2,'accepted')))
chosen=call('works/'+issue['workId']+'/eligibility')['items'][0]['references'][0]
post(ip+'/resolve','pd',dict(chosen=chosen,orderRef='QC1',reason='corrected'),1)
print('PASS rule review, delegation, calendar and conflict handling')
# An unresolved post-approval task remains visible when input rows go stale.
balance_task=task(c)['id']
clock_key=uid()
post('test/clock','data',dict(days=7),key=clock_key)
post('test/clock','data',dict(days=7),key=clock_key)
def tiers():
    return sorted(a['tier'] for a in call('alerts?limit=100')['items'] if a['taskId']==balance_task)
assert tiers()==[1,2,3,4],tiers()
post('test/clock','data',dict(days=3))
assert tiers()==[1,2,3,4,5],tiers()
print("PASS scheduled reminders, district escalation and duplicate timer replay")
assert call('dashboard')['delayedWorks']>0
post('sources/'+source+'/sync','data',dict(kind='incremental'))
post('session/logout','vp',dict(confirm=True));call('me','vp',expect=401)
print('PASS imports, clock, jobs, revocation')
# Local verification overlay. Source imports never touch verification history, and a changed quantity needs a new local check.
hdr=csvdata.splitlines()[0]
def kw1(**changes):
    cells=csvdata.splitlines()[1].split(',')
    names=hdr.split(',')
    for k,v in changes.items():cells[names.index(k)]=v
    return hdr+'\n'+','.join(cells)+'\n'
def blockers():return [x['code'] for x in call(prefix+'eligibility')['items'][0]['blockers']]
assert post('test/batch','data',dict(csv=kw1(name='Keeriparai pipeline rev2',revision='2')))['changed']==1
assert 'verification_pending' not in blockers(),blockers()
print('PASS a source revision that keeps scope and quantity keeps the local check')
assert post('test/batch','data',dict(csv=kw1(name='Keeriparai pipeline rev2',revision='3',measuredQty='900')))['changed']==1
assert 'verification_pending' in blockers(),blockers()
print('PASS a changed quantity requires a new local check')
item=call(prefix+'agreements')['items'][0]['items'][0]['itemId']
entry2=dict(workId=w,itemId=item,bookRef='MB2',page='8',fromQty='0',toQty='900',unit='m',measuredAt=now(),**proof)
m2=post('measurements','ae',entry2)
post('measurements/'+m2['id']+'/check','aee',dict(accept=False,reason='field mismatch',**proof),1)
assert 'disputed' in blockers(),blockers()
issue=[c for c in call('conflicts','data')['items'] if c['workId']==w and c['kind']=='verification' and c['state']=='open'][0]
post('conflicts/'+issue['id']+'/resolve','pd',dict(chosen=call(prefix+'eligibility')['items'][0]['references'][0],orderRef='VER1',reason='rechecked'),issue['version'])
assert 'disputed' not in blockers(),blockers()
m3=post('measurements','ae',dict(entry2,bookRef='MB3',page='9'))
post('measurements/'+m3['id']+'/check','aee',dict(accept=True,reason='confirmed',**proof),1)
assert 'verification_pending' not in blockers() and 'disputed' not in blockers(),blockers()
print('PASS a quarantined rejection is held until resolved, then a fresh check restores eligibility')
post('measurements/'+m3['id']+'/check','aee',dict(accept=False,reason='late change',**proof),2,expect=-409)
print('PASS a current verification cannot be overwritten by a second check')
m4=post('measurements','ae',dict(entry2,bookRef='MB4',page='10'))
def race(_):
    try:return post('measurements/'+m4['id']+'/check','aee',dict(accept=True,reason='parallel',**proof),1)
    except AssertionError as e:
        assert 'STALE' in str(e),e
        return None
with concurrent.futures.ThreadPoolExecutor(2) as pool:results=list(pool.map(race,range(2)))
assert sum(r is not None for r in results)==1,results
print('PASS concurrent checks of one measurement: one succeeds, the other is refused as stale')
# Put the register back to the verified quantity. The 900 checks stay in history.
assert post('test/batch','data',dict(csv=kw1(name='Keeriparai pipeline',revision='4')))['changed']==1
assert 'verification_pending' not in blockers(),blockers()
print('PASS local verification overlay')
# Administrator input profiles: a provider export with its own headers and units is drafted, reviewed
# by a different officer, staged, published and then shown in the officer register. Synthetic data only.
def input_profiles():
    IST=datetime.timezone(datetime.timedelta(hours=5,minutes=30))
    PROFILE={
     'columns':{'code':'Work ID','name':'Work name','block':'Block','scheme':'Scheme','basis':'Basis','progressBps':'Progress %',
       'triggerBps':'Trigger %','estimatePaise':'Estimate (Rs)','capQty':'Cap qty','measuredQty':'Measured qty','coveredQty':'Covered',
       'reservedQty':'Reserved','ratePaise':'Rate (Rs)','checked':'Checked','qc':'QC','scopeApproved':'Scope approved',
       'registerComplete':'Register complete','revision':'Revision','agreement':'Agreement','bookRef':'Measurement book','unit':'Unit','asOf':'Watermark'},
     'ignore':['Provider note'],
     'scale':{'progressBps':'percent','triggerBps':'percent','estimatePaise':'rupees','ratePaise':'rupees'},
     'values':{'basis':{'Running Account':'running'},'qc':{'Accepted':'accepted'},'checked':{'Yes':'true','No':'false'},
       'scopeApproved':{'Yes':'true','No':'false'},'registerComplete':{'Yes':'true','No':'false'}},
     'asOf':{'format':'dd/mm/yyyy hh:mm','timezone':'Asia/Kolkata'}}

    stamp=(datetime.datetime.now(IST)-datetime.timedelta(minutes=2)).strftime('%d/%m/%Y %H:%M')
    header='Work ID,Work name,Block,Scheme,Basis,Progress %,Trigger %,Estimate (Rs),Cap qty,Measured qty,Covered,Reserved,Rate (Rs),Checked,QC,Scope approved,Register complete,Revision,Agreement,Measurement book,Unit,Watermark,Provider note'
    rows=[
     f'KW-900,Culvert repair,BLK-1,PIPE,Running Account,35%,35,"1,50,000.00",100,40,0,0,"150.50",Yes,Accepted,Yes,Yes,1,AGR-9,MB-9,sqm,{stamp},first',
     f'KW-901,Drain lining,BLK-1,PIPE,Running Account,50,50,"2,00,000",200,80,0,0,"120",Yes,Accepted,Yes,Yes,1,AGR-9,MB-9,m,{stamp},second']
    export=(header+'\n'+'\n'.join(rows)+'\n').encode()

    # 1. A data operator drafts the profile. Authority is limited to the ingest permission.
    call('mappings','ae',{'code':'tnrd-sample','spec':PROFILE},expect=403)
    draft=call('mappings','data',{'code':'tnrd-sample','spec':PROFILE})
    assert draft['state']=='draft' and draft['profileVersion']==1 and draft['version']==1,draft
    mapping=draft['id']

    # 2. Publishing needs the publish permission, which the drafting operator does not hold. Independence (author differs
    # from reviewer) is also enforced by the database check and the handler; seeded accounts cannot exercise it.
    call(f'mappings/{mapping}/review','data',{'decision':'publish'},1,expect=403)
    call(f'mappings/{mapping}/review','ae',{'decision':'publish'},1,expect=403)
    assert call('mappings','data')['items'][0]['state']=='draft'

    # 3. A different officer publishes the exact draft version.
    published=call(f'mappings/{mapping}/review','pd',{'decision':'publish'},1)
    assert published['state']=='published' and published['reviewerId'] and published['version']==2,published

    # 4. A draft cannot be used, and a published profile can.
    draft2=call('mappings','data',{'code':'tnrd-sample','spec':PROFILE})
    assert draft2['profileVersion']==2
    upload_body={'fileName':'provider-export.csv','mime':'text/csv','kind':'import','bytes':len(export),'sha256':hashlib.sha256(export).hexdigest()}
    artifact=call('artifacts','data',upload_body)['id']
    call(f'artifacts/{artifact}/content','data',export)
    job_body={'sourceId':call('sources','data')[0]['sourceId'],'artifactId':artifact,'mappingVersion':'kw.csv.v1','format':'csv'}
    call('imports','data',dict(job_body,mappingId=draft2['id']),expect=-409)   # draft: not usable
    call(f'mappings/{draft2["id"]}/review','pd',{'decision':'reject'},1)

    job=call('imports','data',dict(job_body,mappingId=mapping))
    batch=call('imports/'+job['resourceIds'][0],'pd')
    assert batch['state']=='preview',batch
    assert batch['validRows']==2 and batch['invalidRows']==0,batch
    assert batch['mappingId']==mapping,batch
    first=batch['previewRows'][0]
    assert first['code']=='KW-900' and first['progressBps']==3500 and first['estimatePaise']==15000000 and first['basis']=='running',first
    assert 'Provider note' not in first,'ignored column leaked into the register'

    # 5. The same bytes cannot be staged under a second profile or none. The reviewed batch is the only one.
    call('imports','data',job_body,expect=-409)

    # 6. A different officer publishes the reviewed checksum. The officer register then shows the provider's works.
    call('imports/'+job['resourceIds'][0]+'/commit','data',{'checksum':batch['checksum']},batch['version'],expect=403)
    call('imports/'+job['resourceIds'][0]+'/commit','pd',{'checksum':batch['checksum']},batch['version'])
    codes={w['code']:w for w in call('works','ae')['items']}
    assert 'KW-900' in codes and 'KW-901' in codes,sorted(codes)
    assert codes['KW-900']['name']=='Culvert repair' and codes['KW-900']['estimatePaise']==15000000,codes['KW-900']
    assert codes['KW-901']['estimatePaise']==20000000 and codes['KW-901']['physicalBps']==5000,codes['KW-901']
    assert call('imports/'+job['resourceIds'][0],'pd')['state']=='committed'
    assert call('imports/'+job['resourceIds'][0],'pd')['mappingId']==mapping
    print('PASS input profile: draft, independent review, staged mapping, publication and officer register')

def connectors():
    # The HTTPS connector is disabled, so no worker pass fetches it. The watched-folder connector names a file that
    # does not exist, so a run records FILE_MISSING without degrading the register. tests/connectors.py covers the flows.
    off=call('connectors','pd',{'name':'journey-feed','kind':'https_feed','endpoint':'https://feeds.example.org/register.csv','intervalMinutes':60,'enabled':False})
    assert off['enabled'] is False and off['version']==1 and 'lastSuccessAt' not in off,off
    assert call('connectors/'+off['id']+'/update','pd',{'intervalMinutes':120},ver=1)['version']==2
    call('connectors/'+off['id']+'/run','data',{},expect=409)
    drop=call('connectors','pd',{'name':'journey-drop','kind':'file_drop','endpoint':'journey-missing.csv','intervalMinutes':5})
    queued=call('connectors/'+drop['id']+'/run','data',{})
    assert queued['enabled'] is True and queued['nextRunAt'],queued
    assert any(c['name']=='journey-drop' for c in call('connectors','data')['items'])
    print('PASS connector administration')

input_profiles()
connectors()
print('SUCCESS',len(seen),'unique operations,',len(negative),'expected failures')
# Sign-in needs enrolled credentials, so tests/auth.py exercises it after this journey.
seen.add(('POST','/auth/login'))
missing=[o['path'] for o in ops if (o['method'],o['path']) not in seen and not o['path'].startswith(('/identity/', '/auth/enrollment/'))]
assert not missing,missing

if os.getenv('KW_RECORD_EXAMPLES'):
    with open(os.environ['KW_RECORD_EXAMPLES'],'w') as out:json.dump(examples,out,indent=2)
