import datetime,json,os,pathlib,subprocess,threading,time
r=pathlib.Path('/home/ubuntu/agent-runtime');d=pathlib.Path((r/'.artifacts/qualification-session/LATEST').read_text().strip());keys=json.loads(pathlib.Path('/root/agent-runtime-qualification-credentials.json').read_text())
def red(s):
 for v in keys.values():s=s.replace(v,'[REDACTED]')
 return s
stop=threading.Event();seen=set()
def observe():
 with (d/'routed-host-observations.jsonl').open('w') as output:
  while not stop.is_set():
   for f in pathlib.Path('/var/lib/agent-runtime/jails/.host-state').glob('*.json'):
    try:
     rec=json.loads(f.read_text());pid=rec.get('pid')
     if not pid or (f.stem,pid) in seen:continue
     proc=pathlib.Path('/proc')/str(pid)
     status=dict(l.split(':',1) for l in (proc/'status').read_text().splitlines() if ':' in l)
     group=pathlib.Path('/sys/fs/cgroup')/rec['cgroup_parent']/f.stem
     row={'observed_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'machine_id':f.stem,'pid':pid,'uid':rec['uid'],'gid':rec['gid'],'ready':rec.get('ready',False),'process_status':{k:status.get(k,'').strip() for k in ['State','Uid','Gid','Seccomp','Threads','VmRSS']},'process_cgroup':(proc/'cgroup').read_text().strip(),'limits':{n:(group/n).read_text().strip() for n in ['cpu.max','memory.max','pids.max','memory.events','pids.current','cpu.stat']}}
     output.write(json.dumps(row)+'\n');output.flush();seen.add((f.stem,pid))
     evidence={}
     for name,args in {'host_links':['ip','-j','link'],'host_routes':['ip','-j','-4','route','show','table','all'],'host_nft':['nft','-a','list','ruleset'],'namespaces':['ip','netns','list'],'namespace_links':['ip','-n','ar-'+f.stem,'-j','link'],'namespace_nft':['ip','netns','exec','ar-'+f.stem,'nft','-a','list','ruleset']}.items():
      p=subprocess.run(args,capture_output=True,text=True,timeout=5);evidence[name]={'exit_code':p.returncode,'stdout':p.stdout,'stderr':p.stderr}
     lease=pathlib.Path('/var/lib/agent-runtime/network-leases')/(f.stem+'.json')
     if lease.exists():evidence['lease']=json.loads(lease.read_text())
     (d/('network-'+f.stem+'-'+str(pid)+'.json')).write_text(json.dumps(evidence,indent=2)+'\n')
    except (OSError,ValueError,KeyError,subprocess.TimeoutExpired):continue
   stop.wait(.25)
thread=threading.Thread(target=observe,daemon=True);thread.start()
start=datetime.datetime.now(datetime.timezone.utc).isoformat();mark=time.monotonic()
env=dict(os.environ,RUNTIME_VERIFY_KVM='1',RUNTIME_VERIFY_CLI='/usr/bin/agent-runtime',RUNTIME_VERIFY_STORAGE='/var/lib/agent-runtime',RUNTIME_VERIFY_SOCKET='/run/agent-runtime/host.sock',RUNTIME_VERIFY_JAIL_ROOT='/var/lib/agent-runtime/jails',RUNTIME_VERIFY_ARGS='--iterations 2 --parallel 2 --memory 512 --resize-to 3 --network-fixture /etc/agent-runtime/qualification-network.json --backups',AGENT_RUNTIME_API_KEY=keys['primary'],AGENT_RUNTIME_TEST_OTHER_KEY=keys['other'],PATH='/var/lib/agent-runtime/qualification/noble-20261124:/usr/sbin:/usr/bin:/sbin:/bin')
with (d/'routed-pass.log').open('w') as log:
 p=subprocess.Popen(['/usr/bin/make','verify-infrastructure'],cwd=r,env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True,bufsize=1)
 for line in p.stdout:
  line=red(line);log.write(line);log.flush();print(line,end='',flush=True)
 code=p.wait()
stop.set();thread.join(timeout=10)
latest=max((r/'.artifacts/verification').glob('infrastructure-*/report.json'),key=lambda p:p.stat().st_mtime)
result={'started_at':start,'exit_code':code,'seconds':round(time.monotonic()-mark,3),'report_path':str(latest),'network_requested':True,'backups_requested':True,'observed_vmm_count':len(seen)}
(d/'routed-pass-command.json').write_text(json.dumps(result,indent=2)+'\n');print('COMMAND_RESULT',json.dumps(result));print('REPORT',latest.read_text())
qualified=latest.parent/'qualified-runtime.json'
if qualified.exists():print('QUALIFIED_RUNTIME',qualified.read_text())
for service in ['agent-runtime-host.service','agent-runtime-api.service']:
 p=subprocess.run(['journalctl','-u',service,'--since','2026-11-29 04:29:38','--no-pager','-o','short-iso'],capture_output=True,text=True);(d/(service+'.redacted.log')).write_text(red(p.stdout+p.stderr))
