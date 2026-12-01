import json,os,pathlib,subprocess,time
repo=pathlib.Path('/home/ubuntu/agent-runtime-dev4');root=pathlib.Path('/var/lib/rs7-7532ae8')
revision=subprocess.check_output(['git','rev-parse','HEAD'],cwd=repo,text=True).strip()
base=root/'evidence'/(revision[:12]+'-attempt2')
assert json.loads((base/'verdict.json').read_text())['status']=='QUALIFIED'
assert json.loads((base/'runtime-benchmark.json').read_text())['status']=='PASSED'
out=base/'scale-tiers';out.mkdir(exist_ok=False)
profile=json.loads((base/'host-profile.json').read_text())
profile['allocation_policy']={'host_logical_cpus':os.cpu_count(),'configured_vcpu_budget':4,'maximum_tested_overcommit_ratio':4/os.cpu_count(),'guest_memory_mb':256,'guest_disk_gb':2,'competing_work':'no other verification workload intentionally runs during these tier trials'}
profile['storage']['checkpoint_retention']='benchmark-created checkpoint deleted through the API after successful restore verification'
profile_path=out/'host-profile.json';profile_path.write_text(json.dumps(profile,indent=2)+'\n')
budgets={'scope':'local warmed regression reference, not production SLO or independent acceptance','iterations_per_tier':12,'concurrency_tiers':[1,2,4],'payload_bytes':8388608,'p95_seconds':{'time_to_first_command':45,'guest_command':5,'upload':10,'download':10,'checkpoint':30,'checkpoint_restore':30,'persistent_start':30,'destroy':20}}
(out/'budgets.json').write_text(json.dumps(budgets,indent=2)+'\n')
env=dict(os.environ,**json.loads((root/'credentials.json').read_text()),PYTHONPATH=str(repo/'sdk/python'))
config=json.loads((root/'host.json').read_text());results=[]
for parallel in budgets['concurrency_tiers']:
 name='concurrency-'+str(parallel);report_path=out/(name+'.json')
 cmd=['python3','scripts/benchmark_runtime.py','--socket',config['socket'],'--iterations','12','--parallel',str(parallel),'--payload-bytes','8388608','--confirm-dedicated-host','--host-profile',str(profile_path),'--output',str(report_path)]
 began=time.monotonic()
 with (out/(name+'.log')).open('x') as log:r=subprocess.run(cmd,cwd=repo,env=env,stdout=log,stderr=subprocess.STDOUT,timeout=900)
 row={'name':name,'exit_code':r.returncode,'seconds':round(time.monotonic()-began,3),'log':name+'.log','report':name+'.json'}
 results.append(row);(out/'commands.json').write_text(json.dumps(results,indent=2)+'\n');print(json.dumps(row),flush=True)
 if r.returncode:print((out/(name+'.log')).read_text()[-6000:],flush=True);raise SystemExit(r.returncode)
 report=json.loads(report_path.read_text());assert report['status']=='PASSED' and report['peak_live_workspaces']==parallel,report
 violations={name:report['summary'][name]['p95_seconds'] for name,budget in budgets['p95_seconds'].items() if report['summary'][name]['p95_seconds']>budget}
 row['budget_violations']=violations;(out/'commands.json').write_text(json.dumps(results,indent=2)+'\n')
 if violations:raise SystemExit('Local reference budget exceeded: '+json.dumps(violations))
(out/'verdict.json').write_text(json.dumps({'status':'PASSED_LOCAL_REFERENCE','source_commit':revision,'tiers':3,'iterations':36,'errors':[]},indent=2)+'\n')
print('TIERED_EVIDENCE='+str(out),flush=True)
