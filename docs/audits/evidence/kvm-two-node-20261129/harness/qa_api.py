import json,ssl,urllib.request,urllib.error,pathlib,datetime,os,subprocess
BASE=pathlib.Path('/home/ubuntu/kvm-two-node');PRIVATE=pathlib.Path('/root/kvm-two-node')
KEYS=json.loads((PRIVATE/'control-credentials.json').read_text())
CTX=ssl.create_default_context(cafile='/etc/agent-runtime/qualification-ca.crt')
OP=urllib.request.build_opener(urllib.request.ProxyHandler({}),urllib.request.HTTPSHandler(context=CTX))
def api(method,path,payload=None,identity='admin',key=None,expected=None):
 headers={'Authorization':'Bearer '+KEYS[identity],'Content-Type':'application/json'}
 if key:headers['Idempotency-Key']=key
 request=urllib.request.Request('https://NODE1_PRIVATE_IPV4:18443'+path,headers=headers,data=json.dumps(payload).encode() if payload is not None else None,method=method)
 try:
  with OP.open(request,timeout=330) as r:status=r.status;body=r.read().decode()
 except urllib.error.HTTPError as e:status=e.code;body=e.read().decode()
 try:value=json.loads(body)
 except ValueError:value=body
 row={'at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'method':method,'path':path,'identity':identity,'idempotency_key':key,'status':status,'response':value}
 with (BASE/'evidence/api.jsonl').open('a') as f:f.write(json.dumps(row)+'\n')
 if expected is None:assert 200<=status<300,row
 else:assert status==expected,row
 return value

def sql(query):
 env=dict(os.environ,PGSERVICEFILE='/etc/agent-runtime/qualification-pg-service.conf',PGPASSWORD=KEYS['database_runtime'])
 p=subprocess.run(['psql','--no-psqlrc','--no-password','-qAt','-v','ON_ERROR_STOP=1','service=runtime-qualification'],input=query,capture_output=True,text=True,env=env)
 assert p.returncode==0,p.stderr
 return json.loads(p.stdout)
