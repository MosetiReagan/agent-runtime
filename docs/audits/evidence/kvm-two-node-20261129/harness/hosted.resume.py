import os,sys,pathlib,json,time,uuid,datetime,dataclasses,subprocess,hashlib,shutil,traceback,re
os.environ['SSL_CERT_FILE']='/etc/agent-runtime/qualification-ca.crt';os.environ['no_proxy']='NODE1_PRIVATE_IPV4,127.0.0.1'
sys.path.insert(0,'/home/ubuntu/agent-runtime-dev4/sdk/python');sys.path.insert(0,'/home/ubuntu/kvm-two-node')
from agent_runtime import Client,RuntimeErrorResponse
from qa_api import *
out=BASE/'evidence/hosted';out.mkdir(exist_ok=True);rows=json.loads((out/'results.first-attempt.json').read_text());rows=[r for r in rows if r.get('gate')!='workflow'];owned=json.loads((out/'owned-machines.json').read_text())
client=Client(KEYS['tenant'],'https://NODE1_PRIVATE_IPV4:18443',read_retries=0)
ssh=['ssh','-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','UserKnownHostsFile=/home/ubuntu/.ssh/known_hosts','-i','/home/ubuntu/keys/key3.pem','ubuntu@NODE2_PUBLIC_IPV4']
def save():
 (out/'results.json').write_text(json.dumps(rows,indent=2)+'\n');(out/'owned-machines.json').write_text(json.dumps(owned,indent=2)+'\n')
def record(gate,**details):
 rows.append(dict(gate=gate,status='PASSED',at=datetime.datetime.now(datetime.timezone.utc).isoformat(),**details));save();print(gate,'PASSED',flush=True)
def remote(argv,timeout=40):return subprocess.check_output(ssh+argv,timeout=timeout,text=True)
def transition(m,action,state):
 before={o['id'] for o in m.operations()};getattr(m,action)(idempotency_key='transition-'+str(uuid.uuid4()));deadline=time.monotonic()+180
 while True:
  operations=[o for o in m.operations() if o['id'] not in before]
  if operations:
   assert len(operations)==1,operations
   op=operations[0];assert op['action']==('delete' if action=='destroy' else action),op
   assert op['status']!='FAILED',op
   if op['status']=='SUCCEEDED':break
  assert time.monotonic()<deadline,(action,operations);time.sleep(.5)
 m.wait_for_state(state,timeout=180);record('hosted-operation-complete',machine_id=m.id,operation=op)

def create(label):
 payload={'template':'default','resources':{'cpu':2,'memory_mb':512,'disk_gb':2},'persistence':True,'ports':[]};key='two-node-'+label+'-'+str(uuid.uuid4())
 value=api('POST','/v1/machines',payload,'tenant',key,202);owned.append(value['id']);save();m=client.machines.get(value['id']);m.wait_for_state('RUNNING',timeout=180)
 record('hosted-create-'+label,machine=m.value)
 replay=api('POST','/v1/machines',payload,'tenant',key,200);assert replay['id']==m.id;record('hosted-idempotent-'+label,machine_id=m.id)
 return m
try:
 a=client.machines.get(owned[0]);b=client.machines.get(owned[1]);markers={m.id:('two-node-marker-'+m.id).encode() for m in [a,b]}
 for m in [a,b]:assert m.value['state']=='RUNNING' and m.download('two-node-marker')==markers[m.id]
 record('collector-restart-wait-corrected',detail='Initial collector observed existing RUNNING state immediately after enqueueing restart. Restart operation subsequently SUCCEEDED and both markers matched; corrected collector waits for the new operation to SUCCEED before checking state. First attempt retained.')
 transition(a,'stop','STOPPED');transition(a,'start','RUNNING');assert a.download('two-node-marker')==markers[a.id];transition(a,'restart','RUNNING');assert a.download('two-node-marker')==markers[a.id];record('hosted-stop-start-restart-persistence',machine_id=a.id)
 transition(b,'stop','STOPPED');backup=b.backup();record('hosted-encrypted-backup',source_machine=b.id,backup=backup)
 rejected=api('POST','/admin/machines/'+b.id+'/recover',{'source_node':'qa-node2','target_node':'qa-node1','backup_id':backup['id'],'source_fenced':False,'fencing_reference':'not-fenced-qualification'},key='unfenced-'+str(uuid.uuid4()),expected=400);assert rejected['code']=='INVALID_RECOVERY_REQUEST';record('unfenced-recovery-rejected',code=rejected['code'])
 assert re.fullmatch('[a-f0-9]{32}',b.id) and re.fullmatch('[a-f0-9]{32}',backup['id'])
 relative=pathlib.Path('qa-kvm-20261129')/b.id/(backup['id']+'.arb');source='/var/lib/agent-runtime/two-node-backups/'+str(relative);dest=pathlib.Path('/var/lib/agent-runtime/two-node-replica')/relative;dest.parent.mkdir(parents=True,mode=0o700,exist_ok=True)
 source_hash=remote(['sudo','-n','sha256sum',source]).split()[0];temporary=dest.with_suffix('.partial')
 with temporary.open('xb') as f:
  temporary.chmod(0o600);p=subprocess.Popen(ssh+['sudo','-n','cat','--',source],stdout=subprocess.PIPE,stderr=subprocess.PIPE);shutil.copyfileobj(p.stdout,f,1024*1024);p.stdout.close();err=p.stderr.read().decode();assert p.wait(timeout=30)==0,err;f.flush();os.fsync(f.fileno())
 with temporary.open('rb') as f:target_hash=hashlib.file_digest(f,'sha256').hexdigest()
 assert source_hash==target_hash;temporary.rename(dest)
 record('encrypted-off-host-copy-integrity',source_node='qa-node2',target_node='qa-node1',source_path=source,target_path=str(dest),source_sha256=source_hash,target_sha256=target_hash,size=dest.stat().st_size)
 transition(a,'destroy','DESTROYED');c=create('replacement-node1');assert c.value['node_id']=='qa-node1';c.upload('two-node-marker',b'destination-before-corrupt-restore');transition(c,'stop','STOPPED')
 transition(b,'destroy','DESTROYED');record('planned-source-decommission',machine_id=b.id,state=b.value['state'],qualification_scope='planned transfer after source guest destruction; no external host fencing')
 api('DELETE','/admin/nodes/qa-node2');remote(['sudo','-n','systemctl','stop','agent-runtime-api','agent-runtime-host']);states=remote(['sh','-c',"'systemctl is-active agent-runtime-api agent-runtime-host; true'"]).strip();assert states.splitlines()==['inactive','inactive'],states;record('source-services-stopped-before-restore',states=states.splitlines())
 with dest.open('r+b') as f:f.seek(-1,2);last=f.read(1);f.seek(-1,2);f.write(bytes([last[0]^1]));f.flush();os.fsync(f.fileno())
 try:c.restore_backup(backup['id'],b.id);raise AssertionError('corrupted off-host archive accepted')
 except RuntimeErrorResponse as e:assert e.status==409 and e.code=='RESTORE_FAILED';record('corrupt-off-host-copy-rejected',http_status=e.status,code=e.code)
 transition(c,'start','RUNNING');assert c.download('two-node-marker')==b'destination-before-corrupt-restore';record('failed-off-host-restore-preserved-target-disk');transition(c,'stop','STOPPED')
 with dest.open('r+b') as f:f.seek(-1,2);f.write(last);f.flush();os.fsync(f.fileno())
 with dest.open('rb') as f:assert hashlib.file_digest(f,'sha256').hexdigest()==source_hash
 assert not (pathlib.Path('/var/lib/agent-runtime/two-node-backups')/relative).exists(),'unexpected local primary archive'
 c.restore_backup(backup['id'],b.id);transition(c,'start','RUNNING');assert c.download('two-node-marker')==markers[b.id];record('off-host-replica-restore-and-marker',source_machine=b.id,destination_machine=c.id,source_node='qa-node2',destination_node='qa-node1',primary_absent=True,source_services_stopped=True)
 transition(c,'destroy','DESTROYED');record('hosted-guests-destroyed',machine_ids=owned)
 # Wait for a heartbeat's usage observation; this is metering reconciliation, not a benchmark delay.
 deadline=time.monotonic()+25
 while True:
  usage=sql("SELECT jsonb_build_object('records',(SELECT count(*) FROM usage_records),'cpu_ms',(SELECT coalesce(sum(cpu_milliseconds),0) FROM usage_records),'memory_mb_ms',(SELECT coalesce(sum(memory_mb_milliseconds),0) FROM usage_records),'outbox',(SELECT count(*) FROM billing_outbox));")
  if usage['records']>0 and usage['cpu_ms']>0 and usage['memory_mb_ms']>0:break
  assert time.monotonic()<deadline,usage;time.sleep(.5)
 assert usage['records']==usage['outbox'];record('hosted-usage-and-billing-outbox',**usage)
 jobs=sql("SELECT coalesce(jsonb_agg(to_jsonb(j) ORDER BY created_at),'[]') FROM (SELECT id,machine_id,action,state,created_at,completed_at FROM hosted_jobs) j;");assert jobs and all(j['state']=='DONE' for j in jobs);(out/'jobs.json').write_text(json.dumps(jobs,indent=2)+'\n');record('hosted-queue-completion',count=len(jobs),states=sorted(set(j['state'] for j in jobs)))
 audit=sql("SELECT coalesce(jsonb_agg(to_jsonb(a) ORDER BY sequence),'[]') FROM audit_events a;");(out/'audit.json').write_text(json.dumps(audit,indent=2)+'\n');assert any(a['action']=='complete-create' for a in audit) and any(a['action']=='complete-delete' for a in audit);record('hosted-audit-evidence',count=len(audit))
 nodes=api('GET','/admin/nodes');assert all(n['reserved_cpu']==n['reserved_memory_mb']==n['reserved_disk_gb']==0 for n in nodes);record('hosted-reservations-released',nodes=nodes)
 rows.append({'gate':'external-fenced-failover','status':'BLOCKED_INFRASTRUCTURE','reason':'Node2 IAM role denied EC2 StopInstances and DescribeInstances dry runs; no infrastructure stop executed or source_fenced=true asserted. Planned off-host transfer was tested separately.'});save()
 print('HOSTED_AND_PLANNED_OFFHOST_TRANSFER_PASSED',flush=True)
except Exception:
 rows.append({'gate':'workflow','status':'FAILED','error':traceback.format_exc()});save();print(traceback.format_exc(),flush=True);raise
