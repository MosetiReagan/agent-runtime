import hashlib,json,os,pathlib,subprocess,time,platform
repo=pathlib.Path('/home/ubuntu/agent-runtime-dev4')
root=pathlib.Path('/var/lib/rs7-7532ae8')
revision=subprocess.check_output(['git','rev-parse','HEAD'],cwd=repo,text=True).strip()
output=root/'evidence'/(revision[:12]+'-attempt2')
output.mkdir(parents=True,exist_ok=False)
env=dict(os.environ,**json.loads((root/'credentials.json').read_text()),RUNTIME_VERIFY_KVM='1',PYTHONPATH=str(repo/'sdk/python'))
config=json.loads((root/'host.json').read_text())
manifest=json.loads(pathlib.Path(config['backend']['manifest']).read_text())
def sha(path):
 with pathlib.Path(path).open('rb') as stream:return hashlib.file_digest(stream,'sha256').hexdigest()
subject={'source_commit':revision,'artifacts':{'runtime':sha(root/'bin/host-agent')}}
for a,b in [('kernel','guest_kernel'),('rootfs','guest_rootfs'),('firecracker','firecracker'),('jailer','jailer')]:
 subject['artifacts'][b]=manifest['artifacts'][a]['sha256']
(output/'subject.json').write_text(json.dumps(subject,indent=2)+'\n')
results=[]
def run(name,args,timeout=900):
 began=time.monotonic()
 with (output/(name+'.log')).open('w') as log:
  result=subprocess.run(args,cwd=repo,env=env,stdout=log,stderr=subprocess.STDOUT,timeout=timeout)
 row={'name':name,'exit_code':result.returncode,'seconds':round(time.monotonic()-began,3),'log':name+'.log'}
 results.append(row);(output/'commands.json').write_text(json.dumps(results,indent=2)+'\n');print(json.dumps(row),flush=True)
 if result.returncode: print((output/(name+'.log')).read_text()[-6000:],flush=True);raise SystemExit(result.returncode)
socket=config['socket']
import sys
sys.path.insert(0,str(repo/'sdk/python'))
from runstead import Client
client=Client(env['RUNSTEAD_API_KEY'],'unix://'+socket)
deadline=time.monotonic()+45
while True:
 try:
  identity=client.request('GET','/version')
  assert identity['source_commit']==revision and identity['source_dirty']=='false'
  break
 except OSError:
  if time.monotonic()>deadline: raise
  time.sleep(0.2)

run('lifecycle',['python3','scripts/qualify_runtime.py','--socket',socket,'--iterations','2','--parallel','2','--memory','512','--resize-to','3','--backups','--output',str(output/'qualified-runtime.json')])
for mode in ('resources','recovery'):
 run(mode,['python3','scripts/qualify_host.py',mode,'--jail-root',config['backend']['root'],'--socket',socket,'--output',str(output/(mode+'.json'))])
run('assembly',['python3','scripts/assemble_qualification.py','--profile','local','--runtime',str(output/'qualified-runtime.json'),'--resources',str(output/'resources.json'),'--recovery',str(output/'recovery.json'),'--node-config',str(root/'host.json'),'--cli',str(root/'bin/runstead'),'--output',str(output/'local-profile.json')])
run('gate',['python3','scripts/qualification.py','--profile','local','--evidence',str(output/'local-profile.json'),'--manifest',str(output/'subject.json'),'--source-commit',revision,'--runtime-binary',str(root/'bin/host-agent'),'--output',str(output/'verdict.json')])
cpu=next(line.split(':',1)[1].strip() for line in pathlib.Path('/proc/cpuinfo').read_text().splitlines() if line.startswith('model name'))
memory=int(pathlib.Path('/proc/meminfo').read_text().splitlines()[0].split()[1])*1024
profile={'cpu_model':cpu,'memory_bytes':memory,'storage':{'mount':'/','filesystem':'ext4','replica':'same-host-private-test-directory'},'network':'disabled local profile','cache_state':'warmed image and host cache after qualification','subject':subject}
(output/'host-profile.json').write_text(json.dumps(profile,indent=2)+'\n')
run('benchmark',['python3','scripts/benchmark_runtime.py','--socket',socket,'--iterations','2','--parallel','2','--payload-bytes','1048576','--backups','--confirm-dedicated-host','--host-profile',str(output/'host-profile.json'),'--output',str(output/'runtime-benchmark.json')])
print('EVIDENCE_DIRECTORY='+str(output),flush=True)
