import yaml,json,csv
from copy import deepcopy
a=yaml.safe_load(open('api/target.yaml',encoding='utf-8'))
a['info']={'title':'Kumari Works | Local reference API','version':'0.2.0','description':'Synthetic development and HTTPS pilot profiles. Permission and mode applied per operation. No government endpoints. See docs/handbook.md for constraints. Use bearer + Idempotency-Key on writes.'}
a['security']=[{'token':[]}];a['components']['securitySchemes']={'token':{'type':'http','scheme':'bearer'}}
s=a['components']['schemas'];s['Viewer']['required'].remove('csrfToken')
del s['Viewer']['properties']['csrfToken']
s['RuleInput']['properties']['sourceArtifactId']['description']='Local source reference'
s['Task']['properties']['note']={'type':'string'}
s['Alert']['properties']['recipientAssignmentId']['description']='Recipient at issue'
s['Evidence']['properties']['capture']={'type':'object','properties':{'latitude':{'type':'number','minimum':-90,'maximum':90},'longitude':{'type':'number','minimum':-180,'maximum':180},'accuracyM':{'type':'number','minimum':0},'capturedAt':{'type':'string','format':'date-time'}},'additionalProperties':False,'required':['latitude','longitude','accuracyM','capturedAt']}
s['postEvidenceBody']['properties']['capture']=s['Evidence']['properties']['capture']
s['Upload']['properties']['mime']['enum'].append('application/xml')
s['postImportsBody']['properties']['format']['enum'].append('xml')
s['Import']['properties']['state']['enum'].append('incomplete')
s['Import']['properties'].update(fileName={'type':'string'}, createdAt={'type':'string','format':'date-time'},
                                  previewRows={'type':'array','maxItems':10,'items':{'type':'object'}})
s['ImportPage']=deepcopy(s['RowIssuePage'])
s['ImportPage']['properties']['items']['items']={'$ref':'#/components/schemas/Import'}
s['Task']['properties'].update(localTask={'type':'boolean'},ownerRole={'type':'string'})
s['Claim']['properties']['evidenceIds']={'type':'array','items':{'type':'string','format':'uuid'}}
s['Measurement']['properties']['currentVerification']={'type':'boolean'}
s['Catalog']['properties']['assignments']={'type':'array','items':{
    'type':'object','additionalProperties':False,'required':['id','role','displayName'],
    'properties':{'id':{'type':'string','format':'uuid'},'role':{'type':'string'},'displayName':{'type':'string'}}}}
for amount in ('remainingPaise','allocatedPaise'):
    s['LedgerEvent']['properties'][amount]=s['LedgerEvent']['properties']['amountPaise']
progress={k:s['Work']['properties'][k] for k in ('id','code','name','blockId','scheme','physicalBps','freshness')}
progress['eligibility']=s['Decision']['properties']['state']
for stage in ('physical','measured','verified','quality','submitted','approved','paid'):
    progress[stage]={'type':'boolean'}
s['WorkProgress']={'type':'object','additionalProperties':False,'properties':progress,'required':list(progress)}
s['Dashboard']['properties']['progress']={'type':'array','items':{'$ref':'#/components/schemas/WorkProgress'},
    'description':'One row per visible work. Physical completion, positive measurement, current independent check, QC accepted or exempt, submitted or approved claim, approval, and full undisputed settlement of all approved claims.'}
s['Artifact']['properties']['receivedBytes']={'type':'integer'}
s['Upload']['properties']['bytes'].update(minimum=1,maximum=8388608)
s['Ticket']['properties']['url']={'type':'string'}
s['Feed']['properties']['lagSeconds']['description']='Seconds since source completeness watermark'
s['postExportsBody']['properties']['format']['enum']=['csv']
s['postExportsBody']['properties']['kind']['enum']=['works','payments','audit']
s['postTestEventsBody']={'type':'object','properties':{'claimId':{'type':'string','format':'uuid'},'kind':{'enum':['credit','reversal','failed','instruction','tax']},'reference':{'type':'string','minLength':1,'maxLength':100},'originalId':{'type':'string','format':'uuid'},'amountPaise':{'type':'integer','minimum':1,'maximum':9007199254740991}},'required':['claimId','kind','reference','amountPaise'],'additionalProperties':False}
s['postTestClockBody']['properties']['days']['enum']=[1,3,7]
s['Batch']={'type':'object','properties':{'csv':{'type':'string','maxLength':2000000,'minLength':1}},'required':['csv'],'additionalProperties':False}
s['Device']={'type':'object','properties':{'installation':{'type':'string','format':'uuid'},'pushToken':{'type':'string','maxLength':4096}},'required':['installation'],'additionalProperties':False}
s['Sync']={'type':'object','properties':{'cursor':{'type':'integer'},'changes':{'type':'array','items':{'type':'object'}},'hasMore':{'type':'boolean'}},'required':['cursor','changes','hasMore']}
s['Binary']={'type':'string','format':'binary'}
# Feed degradation and provisional eligibility (db/005_feed_state.sql).
s['Feed']['properties']['state']['enum'].append('degraded')
s['Feed']['properties']['degradedSince']={'type':'string','format':'date-time','description':'When the feed first failed in the current outage'}
s['Feed']['properties']['lastErrorCode']={'type':'string','description':'Fixed code only. No URL or response body is stored'}
s['Decision']['properties']['state']['enum'].append('eligible_provisional')
s['Decision']['properties']['provisional']={'type':'boolean','description':'True while the register is degraded but the watermark is inside the freshness limit'}
s['Dashboard']['properties']['provisionalWorks']={'type':'integer'}
s['Dashboard']['properties']['provisionalUnbilledPaise']={'type':'integer','description':'Provisional value, reported apart from unbilledPaise'}
s['Result']={'type':'object'}
s['Chunk']={'type':'object','properties':{'offset':{'type':'integer','minimum':0},'data':{'type':'string','maxLength':1500000}},'required':['offset','data'],'additionalProperties':False}
s['CommandPage']={'type':'object','properties':{'permissions':{'type':'array','items':{'type':'string'}}}}
paths=a['paths']
def extra(m,path,pr,req,out,title,mode='all'):
 params=[{'in':'path','name':p[1:-1],'schema':{'type':'string','format':'uuid'},'required':True} for p in path.split('/') if p.startswith('{')]
 if m!='get':params.append({'in':'header','name':'Idempotency-Key','required':True,'schema':{'type':'string','format':'uuid'}})
 if path=='/mobile/changes':params.append({'in':'query','name':'since','schema':{'type':'integer','minimum':0}})
 x={'operationId':m+''.join(w.title() for w in path.replace('{','').replace('}','').split('/')),'parameters':params,'summary':title,'x-permission':pr,'x-mode':mode,'responses':{'200':{'description':'Success','content':{('application/json' if out!='Binary' else 'application/octet-stream'):{'schema':{'$ref':'#/components/schemas/'+out}}}},'default':{'$ref':'#/components/responses/Error'}}}
 if req:x['requestBody']={'required':True,'content':{'application/json':{'schema':{'$ref':'#/components/schemas/'+req}}}}
 paths.setdefault(path,{})[m]=x
extra('post','/mobile/devices','read','Device','Result','Register or rotate device token')
extra('post','/mobile/devices/{deviceId}/revoke','read','Action','Result','Remove registration')
extra('get','/mobile/changes','read','','Sync','Fetch ordered work invalidations for local cache')
extra('post','/artifacts/{artifactId}/chunks','upload','Chunk','Artifact','Append at exact offset, verify at completion')
extra('get','/artifacts/{artifactId}/content','download','','Binary','Read authorised content')
extra('post','/test/batch','test','Batch','Result','Apply a synthetic CSV snapshot','test')
s['LoginBody']={'type':'object','properties':{'username':{'type':'string','pattern':'^[a-z0-9._-]{3,64}$'},'password':{'type':'string','minLength':12,'maxLength':1024},'code':{'type':'string','pattern':'^[0-9]{6}$'}},'required':['username','password','code'],'additionalProperties':False}
s['Session']={'type':'object','properties':{'token':{'type':'string','minLength':32,'maxLength':200},'expiresAt':{'type':'string','format':'date-time'}},'required':['token','expiresAt'],'additionalProperties':False}
extra('post','/auth/login','public','LoginBody','Session','Sign in with username, password and authenticator code. Returns a bearer session with an eight-hour absolute and a 20-minute idle lifetime.')
paths['/auth/login']['post']['parameters']=[]
paths['/auth/login']['post']['security']=[]
# Identity setup and administration. Only the bearer/session and invitation endpoints return access material.
def identity_schema(p,required=None):
 return {'type':'object','properties':p,'required':list(p) if required is None else required,'additionalProperties':False}
def identity_ref(name):
 return {'$ref':'#/components/schemas/'+name}
invitation={'type':'string','pattern':'^[A-Za-z0-9_-]{43}$'}
timestamp={'type':'string','format':'date-time'}
uid={'type':'string','format':'uuid'}
reason={'type':'string','minLength':1,'maxLength':500,'pattern':r'\S'}
version={'type':'integer','minimum':1}
state={'enum':['pending','active','suspended']}
display={'type':'string','minLength':1,'maxLength':120,'pattern':r'\S'}
roles=['acc','ae','aee','bdo','col','data','os','pd','prep','qc','review','vp']
access={'role':{'enum':roles},'district':{'type':'boolean'},
        'blockIds':{'type':'array','maxItems':100,'uniqueItems':True,'items':uid},
        'schemes':{'type':'array','maxItems':100,'uniqueItems':True,'items':{'type':'string','minLength':1,'maxLength':100}},
        'limitPaise':{'type':'integer','minimum':0,'maximum':9007199254740991}}
optional_limit=list(access)[:-1]
login=s['LoginBody']['properties']
s['EnrollmentInvitation']=identity_schema({'invitation':invitation,'expiresAt':timestamp})
s['EnrollmentStart']=identity_schema({'invitation':invitation})
s['EnrollmentSetup']=identity_schema({'username':login['username'],
  'setupKey':{'type':'string','pattern':'^[A-Z2-7]{32}$'},'qrPng':{'type':'string','contentEncoding':'base64','contentMediaType':'image/png'},'expiresAt':timestamp})
s['EnrollmentComplete']=identity_schema({'invitation':invitation,'password':login['password'],'code':login['code']})
s['EnrollmentActivated']=identity_schema({'activated':{'const':True}})
s['OfficerCreate']=identity_schema({**access,'username':login['username'],'displayName':display},optional_limit+['username','displayName'])
s['OfficerAccess']=identity_schema({**access,'reason':reason},optional_limit+['reason'])
s['OfficerStatus']=identity_schema({'action':{'enum':['suspend','restore']},'reason':reason})
s['OfficerInvitation']=identity_schema({'kind':{'enum':['enrollment','recovery']},'reason':reason})
s['OfficerAccount']=identity_schema({**s['OfficerCreate']['properties'],'id':uid,'version':version,'status':state},
    s['OfficerCreate']['required']+['id','version','status'])
s['OfficerAccountPage']=identity_schema({'items':{'type':'array','items':identity_ref('OfficerAccount')},
    'asOf':timestamp,'total':{'type':'integer','minimum':0},'nextCursor':{'type':'string'}},['items','asOf','total'])
s['IdentityOptions']=identity_schema({
  'roles':{'type':'array','items':identity_schema({'code':access['role'],'name':display})},
  'blocks':{'type':'array','items':identity_schema({'id':uid,'name':display})},
  'schemes':{'type':'array','items':access['schemes']['items']}})
for suffix,body,result,summary in [
 ('start','EnrollmentStart','EnrollmentSetup','Open an officer invitation. Returns the authenticator setup key and locally rendered QR PNG.'),
 ('complete','EnrollmentComplete','EnrollmentActivated','Confirm the new password and first authenticator code using a single-use invitation.')]:
 path='/auth/enrollment/'+suffix
 extra('post',path,'public',body,result,summary)
 paths[path]['post'].update(parameters=[],security=[],**{'x-sensitive':True})
extra('get','/identity/options','identity_admin','','IdentityOptions','List the approved roles, blocks and schemes.')
extra('get','/identity/officers','identity_admin','','OfficerAccountPage','List managed officer accounts.')
paths['/identity/officers']['get']['parameters']=[
 {'in':'query','name':'limit','schema':{'type':'integer','minimum':1,'maximum':100,'default':25}},
 {'in':'query','name':'cursor','schema':{'type':'string'}}]
extra('post','/identity/officers','identity_admin','OfficerCreate','OfficerAccount','Provision an officer account pending enrollment.')
create=paths['/identity/officers']['post']['responses']
create['201']=create.pop('200')
create['default']=create.pop('default')
for suffix,body,result,summary in [
 ('access','OfficerAccess','OfficerAccount','Change approved role or jurisdiction and revoke sessions.'),
 ('status','OfficerStatus','OfficerAccount','Suspend an officer or restore the account to pending enrollment.'),
 ('invite','OfficerInvitation','EnrollmentInvitation','Issue an initial or recovery invitation. The code is returned once and is never cached.')]:
 path='/identity/officers/{officerId}/'+suffix
 extra('post',path,'identity_admin',body,result,summary)
 op=paths[path]['post']
 op['parameters'].append({'in':'header','name':'If-Match','required':True,'schema':{'type':'string'}})
 if suffix=='invite':
  op['x-sensitive']=True
paths['/me']['get']['x-permission']='self'
rows=[];defs={};routes=[]
extra('get','/imports','source_read','','ImportPage','List reviewed register batches')
paths['/imports']['post']['summary']='Stage CSV, JSON, XML or XLSX snapshots'
# Input profiles: the administrator's column, unit, label and timestamp mapping (db/011_import_mappings.sql).
# A data operator drafts a profile and a different officer publishes it. Uploads may name a published profile.
register_fields=['code','name','block','scheme','basis','progressBps','triggerBps','estimatePaise','capQty','measuredQty','coveredQty','reservedQty','ratePaise','checked','qc','scopeApproved','registerComplete','revision','agreement','bookRef','unit','asOf']
mapping_key={'type':'string','pattern':'^[a-z0-9][a-z0-9-]{1,62}$'}
mapping_spec={'type':'object','additionalProperties':False,'properties':{
 'columns':{'type':'object','propertyNames':{'enum':register_fields},'additionalProperties':{'type':'string','minLength':1,'maxLength':100}},
 'ignore':{'type':'array','maxItems':100,'items':{'type':'string','minLength':1,'maxLength':100}},
 'scale':{'type':'object','propertyNames':{'enum':['progressBps','triggerBps','estimatePaise','ratePaise']},'additionalProperties':{'enum':['percent','rupees']}},
 'values':{'type':'object','propertyNames':{'enum':['basis','qc','checked','scopeApproved','registerComplete','unit','scheme','block']},'additionalProperties':{'type':'object','additionalProperties':{'type':'string','maxLength':250}}},
 'asOf':{'type':'object','additionalProperties':False,'required':['format'],'properties':{'format':{'enum':['rfc3339','unix','dd/mm/yyyy hh:mm','dd-mm-yyyy hh:mm','yyyy-mm-dd hh:mm','dd/mm/yyyy hh:mm:ss','yyyy-mm-dd hh:mm:ss']},'timezone':{'type':'string','minLength':1,'maxLength':64}}}}}
s['MappingInput']=identity_schema({'code':mapping_key,'spec':mapping_spec},['code','spec'])
s['MappingReview']=identity_schema({'decision':{'enum':['publish','reject']}})
s['Mapping']=identity_schema({'id':uid,'code':mapping_key,'profileVersion':{'type':'integer','minimum':1},'version':version,
  'state':{'enum':['draft','published','rejected','retired']},'spec':mapping_spec,'authorId':uid,'reviewerId':uid,'createdAt':timestamp},
  ['id','code','profileVersion','version','state','spec','authorId','createdAt'])
s['MappingPage']=identity_schema({'items':{'type':'array','items':identity_ref('Mapping')},'asOf':timestamp,'total':{'type':'integer','minimum':0},'nextCursor':{'type':'string'}},['items','asOf','total'])
s['postImportsBody']['properties']['mappingId']={'type':'string','format':'uuid','description':'Optional published input profile. Omit for the standard kw.csv.v1 columns.'}
s['Import']['properties']['mappingId']={'type':'string','format':'uuid'}
extra('get','/mappings','source_read','','MappingPage','List input profiles and their review state')
extra('post','/mappings','ingest','MappingInput','Mapping','Save a draft input profile for independent review')
extra('post','/mappings/{mappingId}/review','publish','MappingReview','Mapping','Publish or reject a draft input profile')
create_mapping=paths['/mappings']['post']['responses']
create_mapping['201']=create_mapping.pop('200')
create_mapping['default']=create_mapping.pop('default')
paths['/mappings/{mappingId}/review']['post']['parameters'].append({'in':'header','name':'If-Match','required':True,'schema':{'type':'string'}})
# Scheduled connectors: administrator-owned fetch schedules for the register feed (db/012_connectors.sql).
# Credentials stay in service configuration. Endpoints carry no query string or userinfo.
connector_name={'type':'string','pattern':'^[a-z0-9][a-z0-9-]{1,62}$'}
connector_kind={'enum':['https_feed','postgres_view','file_drop']}
connector_endpoint={'type':'string','maxLength':2048}
connector_profile={'type':'string','pattern':'^([a-z0-9][a-z0-9-]{1,62})?$'}
connector_interval={'type':'integer','minimum':5,'maximum':10080}
s['ConnectorInput']=identity_schema({'name':connector_name,'kind':connector_kind,'endpoint':connector_endpoint,'mappingKey':connector_profile,'intervalMinutes':connector_interval,'enabled':{'type':'boolean'}},['name','kind','intervalMinutes'])
s['ConnectorUpdate']=identity_schema({'endpoint':connector_endpoint,'mappingKey':connector_profile,'intervalMinutes':connector_interval,'enabled':{'type':'boolean'}},[])
s['Connector']=identity_schema({'id':uid,'version':version,'name':connector_name,'kind':connector_kind,'endpoint':connector_endpoint,'mappingKey':mapping_key,
  'intervalMinutes':connector_interval,'enabled':{'type':'boolean'},'nextRunAt':timestamp,'lastAttemptAt':timestamp,'lastSuccessAt':timestamp,
  'lastErrorCode':{'type':'string','maxLength':60},'createdAt':timestamp},
  ['id','version','name','kind','intervalMinutes','enabled','nextRunAt','createdAt'])
s['ConnectorPage']=identity_schema({'items':{'type':'array','items':identity_ref('Connector')},'asOf':timestamp,'total':{'type':'integer','minimum':0},'nextCursor':{'type':'string'}},['items','asOf','total'])
extra('get','/connectors','source_read','','ConnectorPage','List scheduled connectors and their last run')
extra('post','/connectors','publish','ConnectorInput','Connector','Create a scheduled connector for the register feed')
extra('post','/connectors/{connectorId}/update','publish','ConnectorUpdate','Connector','Change endpoint, input profile, interval or enabled state')
# Every POST carries a JSON body in this contract; the run request takes an empty object.
s['ConnectorRun']=identity_schema({},[])
extra('post','/connectors/{connectorId}/run','ingest','ConnectorRun','Connector','Run this connector at the next worker pass')
create_connector=paths['/connectors']['post']['responses']
create_connector['201']=create_connector.pop('200')
create_connector['default']=create_connector.pop('default')
run_connector=paths['/connectors/{connectorId}/run']['post']['responses']
run_connector['202']=run_connector.pop('200')
run_connector['default']=run_connector.pop('default')
paths['/connectors/{connectorId}/update']['post']['parameters'].append({'in':'header','name':'If-Match','required':True,'schema':{'type':'string'}})
paths['/exports']['post']['summary']='Create a district CSV'
paths['/artifacts/{artifactId}/download']['post']['summary']='Return an authenticated content path'
paths['/me']['get']['summary']='Resolve the bearer identity and permissions'
paths['/session/logout']['post']['summary']='Revoke this local token'
paths['/payments/{settlementId}/matches']['post']['summary']='Allocate a payment event with evidence'
paths['/eligibility/preview']['post']['summary']='Evaluate the current imported inputs'

for path in ('/imports/{importId}', '/imports/{importId}/issues','/conflicts','/conflicts/{conflictId}','/sources'):
 paths[path]['get']['x-permission']='source_read'
for path,summary in {
    '/claims/{claimId}/revise':'Correct a returned claim with the same scope and payee',
    '/tasks/{taskId}/inspect':'Record inspection and decision',
    '/tasks/{taskId}/transfer':'Transfer a task to an active same-role identity',
    '/assignments/{id}/revoke':'Revoke an unused acting assignment',
    '/assignments':'Record an acting order for an existing role',
    '/calendars':'Create a working calendar',
    '/visits/{planId}/publish':'Recheck and record a feasible plan',
    '/interventions/preview':'Compare current and hypothetical blocker resolution',
    '/evidence':'Bind a format-checked artifact to a work',
}.items(): paths[path]['post']['summary']=summary
for path,summary in {
    '/imports/{importId}/issues':'List stored issues for a staged batch',
    '/artifacts/{artifactId}':'Read local upload state and byte count',
    '/works/{workId}':'Read one work and its active task IDs',
    '/audit':'Read event summaries filtered by work, claim, officer and time',
}.items():paths[path]['get']['summary']=summary

for path,methods in list(paths.items()):
 if path in ['/test/reset','/tasks/{taskId}/clearance','/works/{workId}/closure']:del paths[path];continue
 for m,x in list(methods.items()):
  x['parameters']=[v for v in x['parameters'] if v['name']!='X-CSRF-Token']
  code=list(x['responses'])[0]
  def media(obj):return next(iter(obj['content'].values()))['schema']
  inp=media(x['requestBody']) if 'requestBody' in x else None
  out=media(x['responses'][code])
  if inp:defs[x['operationId']]=inp
  defs['result'+x['operationId']]=out
  rows.append([m.upper(),path,x['summary'],x['x-mode'],x['x-permission'],code,any(v['name']=='If-Match' for v in x['parameters']),x['operationId']])
  routes.append(dict(Method=m.upper(),Path=path,Name=x['operationId'],Mode=x['x-mode'],Perm=x['x-permission'],Status=int(code),Lock=any(v['name']=='If-Match' for v in x['parameters']),Input=bool(inp)))
  if x.get('x-sensitive'):routes[-1]['Sensitive']=True
json.dump(dict(routes=routes,schemas={'components':{'schemas':s},'operations':defs}),open('internal/service/routes.json','w'),sort_keys=True)
class D(yaml.SafeDumper):
 def ignore_aliases(self,x):return True
yaml.dump(a,open('api/openapi.yaml','w',encoding='utf-8',newline='\n'),Dumper=D,allow_unicode=True,sort_keys=False)
w=csv.writer(open('api/runtime.csv','w',encoding='utf-8',newline=''),lineterminator='\n');w.writerow(['method','path','purpose','mode','permission','status','if_match','operation_id']);w.writerows(rows)
print(len(routes))
