"""Run on the host (root), never inside production containers. No application mounts."""
from release import BIN,checksum,BEFORE,AFTER,ARCH,TARGETS,require,fetch
from render import render
from parts import read_parts
import tarfile,io,subprocess,os,hashlib,stat,json,time,re
from pathlib import Path
BIN=Path('/www/server/nginx/sbin/nginx')
TAG='local/riyue-edge-stream:20261219-test'
LABEL='riyue-edge-stream=20261219-stage'
def ev(x):
 return subprocess.run(x,capture_output=True,text=True,timeout=20)
def make_image():
 assert checksum(BIN)=='6daa54e5004b38780ef357f4dffb3a3befafc3d16acdb6724ffcfa7e6015e51d'
 assert ev(['docker','image','inspect',TAG]).returncode!=0
 files=set([BIN,Path('/usr/bin/openssl'),Path('/usr/bin/python3'),Path('/etc/ld.so.cache')])
 for root in [Path('/www/server/nginx/lib/lua'),Path('/usr/lib/python3.14')]:
  assert root.is_dir()
  for fp in root.rglob('*'):
   if fp.suffix not in ['.py','.so','.lua'] or '__pycache__' in fp.parts or 'test' in fp.parts:continue
   if fp.is_file() and root in fp.resolve().parents:files.add(fp)
 for f in list(files):
  if f in (BIN,Path('/usr/bin/openssl'),Path('/usr/bin/python3')) or f.suffix=='.so':
   dep=ev(['ldd',str(f)])
   assert not dep.returncode and 'not found' not in dep.stdout
   for nam in re.findall(r'(/\S+)\s+\(0x',dep.stdout):files.add(Path(nam))
 b=io.BytesIO()
 with tarfile.open(fileobj=b,mode='w',dereference=True) as tf:
  for f in sorted(files):
   assert f.resolve().is_file()
   tf.add(f,arcname=str(f)[1:],recursive=False)
  for name,content in [('etc/passwd',b'root:x:0:0:root:/:/bin/false\nwww:x:1001:1001:www:/:/bin/false\nnobody:x:65534:65534:nobody:/:/bin/false\n'),('etc/group',b'www:x:1001:\nroot:x:0:\nnobody:x:65534:\n'),('etc/ssl/openssl.cnf',b'# isolated TLS\n')]:
   info=tarfile.TarInfo(name);info.size=len(content);tf.addfile(info,io.BytesIO(content))
  for name in ['www/server/nginx/logs','www/server/nginx/conf','tmp','var/log/riyue-ingress','www/wwwlogs']:
   info=tarfile.TarInfo(name);info.type=tarfile.DIRTYPE;info.mode=0o755 if name!='tmp' else 0o1777;tf.addfile(info)
 p=subprocess.run(['docker','import','-c','LABEL '+LABEL,'-',TAG],input=b.getvalue(),capture_output=True,timeout=70)
 assert p.returncode==0,p.stderr.decode()[:300]
 return dict(image=p.stdout.decode().strip(),bytes=b.tell(),count=len(files),bin=checksum(BIN))
def isolated(code,timeout=45):
 c=json.loads(fetch(['docker','image','inspect',TAG]))[0]
 assert c['Config']['Labels'].get(LABEL.split('=')[0])==LABEL.split('=')[1]
 v=subprocess.run(['docker','run','--network','none','--label',LABEL,'--rm','-i','--pids-limit','80','--memory','384m','--cpus','1.5','-e','PYTHONDONTWRITEBYTECODE=1','-e','PYTHONHOME=/usr',c['Id'],'/usr/bin/python3','-'],input=code,capture_output=True,timeout=timeout,text=True)
 return dict(rc=v.returncode,out=v.stdout[-2000:],err=v.stderr[-650:])

def tests(which):
    root=Path(__file__).resolve().parent
    if ARCH.exists():
        originals=[(ARCH/f'{i}.before').read_bytes() for i in range(3)]
    else:
        originals=[f.read_bytes() for f in TARGETS]
    require([hashlib.sha256(x).hexdigest() for x in originals]==BEFORE, 'input drift')
    pieces=read_parts(root)
    cfg=render(*(x.decode() for x in originals),pieces)
    require([hashlib.sha256(x.encode()).hexdigest() for x in cfg]==AFTER,'unreviewed render')
    if which=='bounds':
        pieces['gate19']=pieces['gate19'].replace('= 30, 45,','= 0.10, 0.45,')
        cfg=render(*(x.decode() for x in originals),pieces)
    require(which in ('bounds','framing','time'),'suite')
    code='proxy,diag,ext='+repr(cfg)+'\n'+(root/'sandbox.py').read_text()+'\n'+(root/f'case_{which}.py').read_text()
    result=isolated(code,160 if which=='time' else 45)
    require(result['rc']==0,'fixture failed')
    return result['out']
