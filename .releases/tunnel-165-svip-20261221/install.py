"""Install the pinned connector without credentials. Read the systemd unit on stdin."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import shutil
import urllib.request

TUNNEL = '1bb3ba46-188f-4246-a5a2-79ed2038093e'
VERSION = '2026.12.2'
DIGEST = '758796d8fdea3c095a6899865e50a7a80b99d12d63a6e0e881ac14dcb1da51c2'
ARTIFACT = 'https://github.com/cloudflare/cloudflared/releases/download/'+VERSION+'/cloudflared-linux-amd64'
APP = Path('/opt/riyue-tunnel-165')
BIN = APP/'cloudflared'
CONF = Path('/etc/riyue-tunnel-165')
TOKEN = CONF/'token'
UNIT = Path('/etc/systemd/system/riyue-tunnel-165.service')


def run(*args):
    return subprocess.run(args,capture_output=True,check=True,timeout=50,text=True).stdout.strip()


def check_path(p):
    if p.resolve()!=p or p.is_symlink():
        raise ValueError('path')
    if p.exists() and (p.stat().st_uid or p.stat().st_mode & 0o022):
        raise ValueError('owner')


def sha(path):
    with path.open('rb') as f:
        return hashlib.file_digest(f,'sha256').hexdigest()


def download(p):
    req=urllib.request.Request(ARTIFACT,headers={'User-Agent':'Riyue-Installer/1.0'})
    with urllib.request.urlopen(req,timeout=25) as src,p.open('xb') as dst:
        for _ in range(48):
            chunk=src.read(1048576)
            if not chunk:break
            dst.write(chunk)
    if sha(p)!=DIGEST:
        raise ValueError('digest')
    p.chmod(0o755)
    if VERSION not in run(str(p),'--version'):
        raise ValueError('version')


def deploy(unit_text):
    if os.getuid()!=0 or os.uname().machine!='x86_64':raise RuntimeError('architecture')
    for p in (APP.parent,CONF.parent,UNIT.parent,APP,CONF,UNIT):check_path(p)
    if any(os.path.lexists(x) for x in [APP,CONF,UNIT]) or shutil.which('cloudflared'):
        raise RuntimeError('conflict')
    if run('ss','-H','-lt','sport = :20365'):raise RuntimeError('metrics busy')
    if run('systemctl','show',UNIT.name,'-p','LoadState','--value')!='not-found':raise RuntimeError('existing service')
    with tempfile.TemporaryDirectory(dir='/opt',prefix='riyue-cf-') as tmp:
        binary=Path(tmp)/'cloudflared'
        download(binary)
        helptext=run(str(binary),'tunnel','run','--help')
        if '--token-file' not in helptext:raise RuntimeError('token file support')
        APP.mkdir(mode=0o755);APP.chmod(0o755)
        CONF.mkdir(mode=0o700)
        os.link(binary,BIN)
        with UNIT.open('x',encoding='utf-8') as f:f.write(unit_text)
        UNIT.chmod(0o644)
        run('systemd-analyze','verify',str(UNIT))
        run('systemctl','daemon-reload')
        return {'binary':run(str(BIN),'--version'),'digest':sha(BIN),'service':sha(UNIT),'state':run('systemctl','show',UNIT.name,'-p','LoadState','--value'),'private':oct(CONF.stat().st_mode&0o777)}

if __name__=='__main__':
    print(json.dumps(deploy(sys.stdin.read())))
