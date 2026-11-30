#!/usr/bin/env python3
"""Record actual non-execution API latency; no results until explicitly run."""
import argparse,json,os,platform,statistics,time,urllib.request
p=argparse.ArgumentParser(description=__doc__);p.add_argument('--url',required=True);p.add_argument('--samples',type=int,default=100);p.add_argument('--output',required=True);a=p.parse_args()
if not 1<=a.samples<=10000:p.error('samples must be 1..10000')
u=urllib.parse.urlparse(a.url)
if u.scheme!='https' and u.hostname not in ('127.0.0.1','localhost','::1'):p.error('HTTPS required for remote API')
key=os.environ.get('RUNSTEAD_API_KEY') or os.environ.get('AGENT_RUNTIME_API_KEY','');samples=[];failures=[]
for i in range(a.samples):
 start=time.perf_counter()
 try:
  request=urllib.request.Request(a.url,headers={'Authorization':'Bearer '+key})
  with urllib.request.urlopen(request,timeout=10) as response:response.read(65536)
  samples.append((time.perf_counter()-start)*1000)
 except Exception as error:failures.append({'sample':i,'error':str(error)})
ordered=sorted(samples)
def percentile(q):return ordered[min(len(ordered)-1,max(0,__import__('math').ceil(q*len(ordered))-1))] if ordered else None
result={'observed_at':time.strftime('%Y-%m-%dT%H:%M:%SZ',time.gmtime()),'client_platform':platform.platform(),'sample_count':a.samples,'successful':len(samples),'failures':failures,'milliseconds':samples,'p50_ms':percentile(.5),'p95_ms':percentile(.95),'p99_ms':percentile(.99),'scope':'API endpoint latency only; client platform is not server hardware qualification'}
with open(a.output,'x') as f:json.dump(result,f,indent=2);f.write('\n')
print(json.dumps({k:v for k,v in result.items() if k!='milliseconds'},indent=2))
