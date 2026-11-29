import http.client,json,os,pathlib,secrets,shutil,signal,socket,subprocess,time,uuid
r=pathlib.Path('/home/ubuntu/agent-runtime');d=pathlib.Path((r/'.artifacts/qualification-session/LATEST').read_text().strip());tag='disk-growth-diagnostic'
base=pathlib.Path('/var/lib/agent-runtime/diag');base.mkdir(mode=0o700,exist_ok=True)
ident='diag-'+uuid.uuid4().hex;root=base/'firecracker'/ident/'root';root.mkdir(parents=True,mode=0o700);uid=399999
asset=pathlib.Path('/var/lib/agent-runtime/qualification/noble-20261124')
shutil.copyfile(asset/'kernel',root/'kernel');os.chmod(root/'kernel',0o400)
subprocess.run(['cp','--sparse=always',str(asset/'rootfs.ext4'),str(root/'rootfs.ext4')],check=True)
with (root/'rootfs.ext4').open('ab') as f:f.truncate(2<<30)
token=secrets.token_hex(32);bootstrap=json.dumps({'version':'1','token':token,'grow_root':True,'rotating_token':True}).encode();(root/'bootstrap.raw').write_bytes(bootstrap+b'\0'*(4096-len(bootstrap)))
for p in [root,root/'kernel',root/'rootfs.ext4',root/'bootstrap.raw']:os.chown(p,uid,uid)
os.chmod(root/'bootstrap.raw',0o400)
cgroup='system.slice/agent-runtime-host.service'
args=[str(asset/'jailer'),'--id',ident,'--exec-file',str(asset/'firecracker'),'--uid',str(uid),'--gid',str(uid),'--chroot-base-dir',str(base),'--cgroup-version','2','--parent-cgroup',cgroup,'--cgroup','cpu.max=100000 100000','--cgroup','memory.max=671088640','--cgroup','pids.max=128','--resource-limit','no-file=256','--resource-limit','fsize=1099511627776','--','--api-sock','/api.sock']
class UnixHTTP(http.client.HTTPConnection):
 def connect(self):
  self.sock=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM);self.sock.settimeout(5);self.sock.connect(str(root/'api.sock'))
results={'id':ident,'purpose':'Measure df before/after real Firecracker block expansion, and mounted block open compatibility; diagnostic shell init only','command':args,'started_at':time.time()};mark=time.monotonic();p=None;fd=None;logpath=d/(tag+'.serial.log')
try:
 with logpath.open('wb') as out:
  p=subprocess.Popen(args,stdin=subprocess.PIPE,stdout=out,stderr=subprocess.STDOUT);fd=os.pidfd_open(p.pid);results['pid']=p.pid
  for _ in range(100):
   if (root/'api.sock').is_socket():break
   if p.poll() is not None:raise RuntimeError('Diagnostic Jailer exited')
   time.sleep(.1)
  bootargs='console=ttyS0 reboot=k panic=1 pci=off root=/dev/vda rw init=/bin/sh agent_runtime.bootstrap=1'
  requests=[('/machine-config',{'vcpu_count':1,'mem_size_mib':512}),('/boot-source',{'kernel_image_path':'/kernel','boot_args':bootargs}),('/drives/rootfs',{'drive_id':'rootfs','path_on_host':'/rootfs.ext4','is_root_device':True,'is_read_only':False}),('/drives/bootstrap',{'drive_id':'bootstrap','path_on_host':'/bootstrap.raw','is_root_device':False,'is_read_only':True}),('/vsock',{'guest_cid':3,'uds_path':'/vsock.sock'}),('/actions',{'action_type':'InstanceStart'})]
  results['vmm_configuration']=[]
  for path,body in requests:
   c=UnixHTTP('localhost',timeout=5);c.request('PUT',path,json.dumps(body),{'Content-Type':'application/json'});response=c.getresponse();data=response.read().decode();c.close();results['vmm_configuration'].append({'path':path,'status':response.status,'body':data})
   if response.status!=204:raise RuntimeError('Diagnostic VMM configuration rejected')
  time.sleep(2);p.stdin.write(b"mount -t proc proc /proc\nmount -t sysfs sysfs /sys\nprintf 'BEFORE_RESIZE\\n'\ncat /sys/class/block/vda/size\ndf -B1 /\npython3 - <<'CHECKOPENS'\nimport os\nfor name,flags in [('O_RDONLY',os.O_RDONLY),('O_RDWR',os.O_RDWR)]:\n try:\n  fd=os.open('/dev/vda',flags);os.close(fd);print('BLOCK_OPEN',name,'PASSED',flush=True)\n except OSError as e:print('BLOCK_OPEN',name,'FAILED',e.errno,str(e),flush=True)\nCHECKOPENS\n");p.stdin.flush();time.sleep(2)
  os.truncate(root/'rootfs.ext4',3<<30)
  c=UnixHTTP('localhost',timeout=5);c.request('PATCH','/drives/rootfs',json.dumps({'drive_id':'rootfs','path_on_host':'/rootfs.ext4'}),{'Content-Type':'application/json'});resp=c.getresponse();results['drive_refresh']={'status':resp.status,'body':resp.read().decode()};c.close()
  results['initial_block_bytes']=2<<30;results['expanded_block_bytes']=3<<30
  time.sleep(1);p.stdin.write(b'printf \'AFTER_BLOCK_RESIZE_BEFORE_FS_RESIZE\\n\'\ncat /sys/class/block/vda/size\ndf -B1 /\n/sbin/resize2fs /dev/vda\nprintf \'RESIZE2FS_EXIT=%s\\n\' "$?"\nprintf \'AFTER_FS_RESIZE_ATTEMPT\\n\'\ndf -B1 /\nsync\nprintf \'DISK_DIAG_END\\n\'\n');p.stdin.flush();time.sleep(4);results['vmm_alive_after_commands']=p.poll() is None
finally:
 if fd is not None:
  if p.poll() is None:signal.pidfd_send_signal(fd,signal.SIGTERM)
  try:p.wait(timeout=10)
  except subprocess.TimeoutExpired:signal.pidfd_send_signal(fd,signal.SIGKILL);p.wait(timeout=10)
  os.close(fd)
 results['exit_code']=p.returncode if p else None;results['seconds']=round(time.monotonic()-mark,3)
 serial=logpath.read_text(errors='replace').replace(token,'[REDACTED]');logpath.write_text(serial)
 group=pathlib.Path('/sys/fs/cgroup')/cgroup/ident
 if group.exists():
  results['cgroup_procs_after']=(group/'cgroup.procs').read_text().strip()
  if not results['cgroup_procs_after']:group.rmdir()
 shutil.rmtree(base/'firecracker'/ident)
 results['cleanup']={'process_exited':p is not None and p.poll() is not None,'jail_removed':not root.exists(),'cgroup_removed':not group.exists()}
 (d/(tag+'.json')).write_text(json.dumps(results,indent=2)+'\n');print('DIAGNOSTIC',json.dumps(results,indent=2));print('GUEST_CONSOLE_TAIL\n'+serial[serial.find('# mount -t proc'):])
