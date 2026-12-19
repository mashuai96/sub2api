"""Run on the ingress host with a reviewed manifest, via the existing SSH transport."""
from render import render
import datetime as dt
import hashlib
import json
import os
import re
import shutil
import signal
import stat
import subprocess
import tempfile
import time
from pathlib import Path

NG = Path('/www/server/nginx')
VHOST = Path('/www/server/panel/vhost/nginx')
LOG = Path('/var/log/riyue-ingress/requests.log')
BIN = NG/'sbin/nginx'
MAIN = NG/'conf/nginx.conf'
SITE = VHOST/'api.riyuexy.cc.conf'
ROUTE = VHOST/'riyuexy.cc.conf'
SFROOT = Path('/opt/safeline/resources/nginx/sites-enabled')
ARCH = Path('/opt/riyue-ingress-20261219-stream')
TARGETS = [
    VHOST/'proxy/api.riyuexy.cc/1b1b5dbebd871d674cfed9a0e4c97b41_api.riyuexy.cc.conf',
    VHOST/'0.06-riyue-ingress-timing.conf',
    VHOST/'extension/api.riyuexy.cc/ingress-timing.conf',
]
NAMES = ['sub2api-9006', 'sub2api-9007', 'sub-ms-9009', 'sub-ms-9010',
         'acx-app', 'acx-app-29007', 'safeline-tengine', 'riyue-acx-internal-18083']
STAMP = dt.timezone(dt.timedelta(hours=8))
def require(ok, name):
    if not ok:
        raise RuntimeError(name)
def clock():
    return dt.datetime.now(STAMP).isoformat(timespec='seconds')
def digest(data):
    return hashlib.sha256(data).hexdigest()
def checksum(path):
    return digest(path.read_bytes())
def classify(path):
    statinfo = path.stat()
    return [statinfo.st_uid, statinfo.st_gid, stat.S_IMODE(statinfo.st_mode)]
def fetch(args):
    return subprocess.check_output(args, stderr=subprocess.DEVNULL, timeout=10).decode().strip()
def master():
    pid = int((NG/'logs/nginx.pid').read_text())
    require(Path('/proc', str(pid), 'exe').resolve(strict=True) == BIN, 'NGINX executable')
    cmd = Path('/proc', str(pid), 'cmdline').read_bytes()
    require(b'master process' in cmd and str(MAIN).encode() in cmd, 'NGINX master config')
    return pid
def inspect_services():
    return {c['Name'].lstrip('/'): c for c in json.loads(fetch(['docker','inspect',*NAMES]))}
def service_record(services):
    return {name:[c['Id'], c['Image'], c['State']['StartedAt'], c['State']['Status'],
                  c['State'].get('Health',{}).get('Status'), c['State']['Pid']]
            for name, c in services.items()}
INPUT_ARCH = ARCH
ARCH = Path('/opt/riyue-ingress-20261219-stream-metrics')
INPUT_HASHES = ['277de94e18eaec4ec2f778df1c25413396491d5f2c39c32a2d0db5af753979d8','748a5f3600ece9a2d8ec5a57d25897e9fab9848994c99465be90957680211e99','b7be45d9a8596e1dd1ea159dd3636bbb414f3549b353ba469febbeb7a4708cd2']
BEFORE = ["6f3a87db52932519682922200b92c68a4ae35d4278272749cc5aca55a76d02fe","b03c8bff62b3df03095ac1518f68b685e8a273115cdb4c52b4275ea998776dde","af3ed32bec9fb6c4cb700265df12e33a3f44dc5ede6d837c2cc79eef7f979e36"]
AFTER = ["81a8fdabcac18877bcf3a2165f946220ec3779ab5df9ec320ef262a0924ef033","d554992637252afa6cb2489b2e97b1383aab834ebd79a5fe29f7c29c316c05e3","03e524560f6e2c1085c1b599c9c634e4a89d6b85704f686fbc0e552517f0c999"]

def inputs():
    require(INPUT_ARCH.resolve(strict=True)==INPUT_ARCH and classify(INPUT_ARCH)==[0,0,0o700],'source archive')
    files=[INPUT_ARCH/f'{i}.before' for i in range(3)]
    require(all(x.is_file() and not x.is_symlink() and classify(x)==[0,0,0o600] for x in files),'source permissions')
    bodies=[x.read_bytes() for x in files]
    require([digest(x) for x in bodies]==INPUT_HASHES, 'original archived inputs')
    return bodies
STABLE = {
    str(BIN): '6daa54e5004b38780ef357f4dffb3a3befafc3d16acdb6724ffcfa7e6015e51d',
    str(MAIN): '071ce3ce431910842e27531799d40bdab3bdd655966513c47fc5913cd4006c20',
    str(SITE): '7d0f4c75b82e2f9f9fb27d9e92f3b3082182c58af7d5593afefc0a8d013edc2a',
    str(ROUTE): '826828bf23a8530fa6623d96e6a7dc905c2f3fe0c2a7ef0aa7830fcceff5ff18',
    str(SFROOT/'IF_backend_7'): '77ed586676eb6554fd80274d91fa27f86441258734e94e8d97f6d59a732ceae2',
    str(SFROOT/'IF_backend_4'): '60d068e9404c9b328f38b27b9af4373a80b3d3dc768ed627ddc99675e437153e',
}

def snapshot():
    require(os.geteuid() == 0 and __debug__, 'root, assertions enabled')
    pid = master()
    services = inspect_services()
    waf = services['safeline-tengine']['State']['Pid']
    internal = services['riyue-acx-internal-18083']['State']['Pid']
    workers = {}
    ps = [r.split(None, 4) for r in fetch(['ps','-eo','pid=,ppid=,uid=,gid=,args=']).splitlines()]
    for key,pp,uid,gid,total in [('edge',pid,1001,1001,32),('waf',waf,203,100,32),('bridge',internal,101,101,2)]:
        ids = []
        for rm, parent, user, group, name in ps:
            if int(parent) == pp and 'worker process' in name:
                require([int(user),int(group)] == [uid,gid], key+' worker UID/GID')
                if 'shutting down' not in name:
                    ids.append(int(rm))
        require(len(ids)==total, key+' worker count')
        workers[key] = sorted(ids)
    temps = {}
    for label, root, dirs, uid, gid in [
        ('edge',NG,['proxy_temp_dir','client_body_temp','fastcgi_temp','uwsgi_temp','scgi_temp'],1001,0),
        ('waf',Path(f'/proc/{waf}/root/usr/local/nginx'),['proxy_temp','client_body_temp','fastcgi_temp','uwsgi_temp','scgi_temp'],203,0),
        ('bridge',Path(f'/proc/{internal}/root/tmp'),['.','proxy','fastcgi','uwsgi','scgi'],101,101)]:
        for d in dirs:
            loc = root / d
            info = classify(loc)
            require(not loc.is_symlink() and loc.is_dir() and info == [uid,gid,0o700], label+' tmp owner/mode')
            temps[label+'/'+d] = info
    for x in [*TARGETS,LOG]:
        require(x.resolve(strict=True)==x and x.is_file() and classify(x)==[0,0,0o600], 'unsafe file '+str(x))
    require(classify(LOG.parent)==[0,0,0o700], 'log parent')
    bridge = Path(next(m['Source'] for m in services['riyue-acx-internal-18083']['Mounts']
                       if m['Destination']=='/etc/nginx/nginx.conf'))
    extra = {BIN,MAIN,SITE,ROUTE,bridge,Path('/etc/logrotate.d/riyue-ingress')}
    for folder in [NG/'conf',VHOST,Path('/etc/riyue-geo-access/nginx')]:
        extra.update(f for f in folder.rglob('*.conf') if f.is_file())
    extra.update(f for f in SFROOT.iterdir() if f.is_file())
    other = {str(f):checksum(f) for f in sorted(extra.difference(TARGETS))}
    return dict(master=pid,workers=workers,temps=temps,containers=service_record(services),
                current=[checksum(x) for x in TARGETS],other=other)

def verify_base(s):
    require(s['current']==BEFORE,'original hashes')
    for k,expected in STABLE.items():
        require(s['other'][k]==expected, 'independent change '+k)
    for n in NAMES:
        row = s['containers'][n]
        if n == 'sub-ms-9010':
            require(row[3]=='exited',n+' slot')
        else:
            require(row[3]=='running' and row[4] in [None,'healthy'],n+' state')
    require(not ARCH.exists() and not ARCH.is_symlink() and ARCH.parent.resolve()==ARCH.parent,'archive')
    require(shutil.disk_usage(ARCH.parent).free>1024**3,'disk')

def summary(s):
    return dict(at=clock(),master=s['master'],workers={k:len(v) for k,v in s['workers'].items()},
                stable_fingerprint=digest(json.dumps(s,sort_keys=True).encode()),
                other_files=len(s['other']),other=digest(json.dumps(s['other'],sort_keys=True).encode()),
                active=[n for n,v in s['containers'].items() if v[3]=='running'],
                free=shutil.disk_usage(ARCH.parent).free,current=s['current'])

def check_live(expected):
    require(snapshot() == expected, 'drift before syntax check')
    try:
        r = subprocess.run([str(BIN),'-t','-c',str(MAIN)], capture_output=True, timeout=15)
    finally:
        require(snapshot() == expected, 'worker, temp or file drift during syntax check')
    require(r.returncode == 0 and b'successful' in r.stderr and b'[warn]' not in r.stderr,
            'actual syntax check failed or warned')

def save_private(path, data):
    with os.fdopen(os.open(path,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600),'wb') as out:
        out.write(data)
        out.flush()
        os.fsync(out.fileno())

def record(name, obj):
    save_private(ARCH/name, json.dumps(obj,sort_keys=True,indent=2).encode())

def replace_one(p, old, data, new):
    require(digest(data)==new and p.resolve(strict=True)==p,'unexpected replacement')
    handle, name = tempfile.mkstemp(prefix='.ry-stream-',dir=p.parent)
    try:
        with os.fdopen(handle,'wb') as f:
            f.write(data)
            f.flush()
            os.fsync(f.fileno())
        require(classify(Path(name))==[0,0,0o600] and checksum(p)==old, 'pending edit conflict')
        os.replace(name,p)
    finally:
        Path(name).unlink(missing_ok=True)

def changed_workers(old):
    deadline = time.monotonic()+12
    while time.monotonic()<deadline:
        time.sleep(.35)
        try:
            cur = snapshot()
        except RuntimeError as e:
            if str(e)=='edge worker count':
                continue
            raise
        if not set(cur['workers']['edge']).intersection(old['workers']['edge']):
            require(cur=={**old,'workers':{**old['workers'],'edge':cur['workers']['edge']}},'external drift')
            return cur
    raise RuntimeError('reload unverified')

def build(parts):
    originals = [v.read_bytes() for v in TARGETS]
    require([digest(x) for x in originals]==BEFORE,'release base changed')
    result = render(*(x.decode() for x in inputs()), parts)
    candidate = [x.encode() for x in result]
    require([digest(x) for x in candidate]==AFTER,'candidate differs from sandbox')
    return originals,candidate

def sync_dir(path):
    fd = os.open(path, os.O_DIRECTORY|os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)

def validate_arch():
    require(ARCH.resolve(strict=True)==ARCH and classify(ARCH)==[0,0,0o700],'archive identity')
    for p in ARCH.iterdir():
        require(p.is_file() and not p.is_symlink() and classify(p)==[0,0,0o600], 'archive permissions')
    saved = json.loads((ARCH/'baseline.json').read_bytes())
    require(saved['current']==BEFORE,'archive baseline')
    for label, expected in [('before',BEFORE),('after',AFTER)]:
        require([checksum(ARCH/f'{i}.{label}') for i in range(3)]==expected, 'archive '+label)
    return saved

def restore(reloaded, limit):
    saved = validate_arch()
    require(0 <= limit <= 3,'restore count')
    for i in reversed(range(limit)):
        p = TARGETS[i]
        if checksum(p)==AFTER[i]:
            replace_one(p,AFTER[i],(ARCH/f'{i}.before').read_bytes(),BEFORE[i])
            sync_dir(p.parent)
    cur = snapshot()
    require(cur['current']==BEFORE and cur['master']==saved['master'], 'restore conflict')
    if reloaded:
        require(cur['other']==saved['other'], 'check independent changes before reload')
    check_live(cur)
    if reloaded:
        os.kill(cur['master'],signal.SIGHUP)
        cur = changed_workers(cur)
    record('restored.json',cur)
    return summary(cur)

def deploy(parts, fingerprint, apply=False):
    base = snapshot()
    verify_base(base)
    require(summary(base)['stable_fingerprint']==fingerprint, 'refresh inventory')
    originals,candidate = build(parts)
    if not apply:
        return dict(base=summary(base),rendered=AFTER)
    check_live(base)
    ARCH.mkdir(mode=0o700)
    record('baseline.json',base)
    for i in range(3):
        save_private(ARCH/f'{i}.before',originals[i])
        save_private(ARCH/f'{i}.after',candidate[i])
    sync_dir(ARCH)
    require(validate_arch()==base,'backup verification')
    n = 0
    reloaded = False
    try:
        require(snapshot()==base,'drift before install')
        for i,p in enumerate(TARGETS):
            replace_one(p,BEFORE[i],candidate[i],AFTER[i])
            n += 1
            sync_dir(p.parent)
        updated = {**base,'current':AFTER}
        check_live(updated)
        require(master()==base['master'], 'master changed')
        os.kill(base['master'],signal.SIGHUP)
        reloaded = True
        active = changed_workers(updated)
        record('activation.json',active)
        sync_dir(ARCH)
        return dict(before=summary(base),after=summary(active),archive=str(ARCH),verified=True)
    except BaseException:
        if n:
            restore(reloaded,n)
        raise

def rollback():
    validate_arch()
    require(not (ARCH/'restored.json').exists(),'already restored')
    active = json.loads((ARCH/'activation.json').read_bytes())
    require(active['current']==AFTER and snapshot()==active,'manual reconciliation required')
    return restore(True,3)
