"""Prepare the verified Sub frontend in a scratch tree; never edit the published tree."""
from pathlib import Path
from shutil import copytree, copyfile, ignore_patterns
import argparse, hashlib, json, subprocess, os, re, sys

ROOT = Path(__file__).resolve().parents[1]
REPO = ROOT.parents[1]
BASE = REPO/'frontend' if ROOT.parent.name=='clients' else REPO/'.release-work/subms3-ms100-20270101/source/frontend'
PIN = 'e9e1e42268e553ed816b405debdefc3f362b2969'
WORK = REPO/'.build/riyue-android-20270102'
XLSX = '12c1d30764943c34422c1f8f078f5ce47a93851ce2a78e4db627634d8e2d1834'

def digest(directory):
    h=hashlib.sha256()
    for f in sorted(p for p in directory.rglob('*') if p.is_file()):
        h.update(f.relative_to(directory).as_posix().encode()+b'\0'+hashlib.sha256(f.read_bytes()).digest())
    return h.hexdigest()

def install(base, stage, vendor):
    if vendor:
        assert digest(vendor)==XLSX, 'Use the reviewed SheetJS 0.20.3 distribution'
        dest=stage.parent/'sheetjs'
        if not dest.exists(): copytree(vendor,dest)
        assert digest(dest)==XLSX
        url='https://cdn.sheetjs.com/xlsx-0.20.3/xlsx-0.20.3.tgz'
        pkg=json.loads((base/'package.json').read_text(encoding='utf8'))
        assert pkg['dependencies']['xlsx']==url
        pkg['dependencies']['xlsx']='link:../sheetjs'
        (stage/'package.json').write_text(json.dumps(pkg,indent=2),encoding='utf8')
        lock=(base/'pnpm-lock.yaml').read_text(encoding='utf8')
        assert lock.count('        specifier: '+url)==1
        for k in ('specifier','version'):
            lock=lock.replace('        '+k+': '+url,'        '+k+': link:../sheetjs')
        (stage/'pnpm-lock.yaml').write_text(lock,encoding='utf8')
    subprocess.run(['pnpm.cmd' if os.name=='nt' else 'pnpm','install','--ignore-scripts','--frozen-lockfile',
        '--prefer-offline','--reporter=append-only'],cwd=stage,check=True)

def prepare():
    ap=argparse.ArgumentParser()
    ap.add_argument('--base',type=Path,default=BASE)
    ap.add_argument('--stage',type=Path,default=WORK/'frontend')
    ap.add_argument('--sheetjs',type=Path)
    ap.add_argument('--deps',action='store_true')
    args=ap.parse_args()
    stage=args.stage.resolve()
    base=args.base.resolve()
    if stage==base or base in stage.parents or stage in base.parents or stage==ROOT or ROOT in stage.parents:
        sys.exit('An isolated staging path is required')
    if not stage.exists():
        copytree(base,stage,ignore=ignore_patterns('node_modules','.git','.env*','dist','*.tsbuildinfo','coverage','*.log'))
    if not (stage/'package.json').is_file():sys.exit('Missing frontend package.json')
    if args.deps: install(base,stage,args.sheetjs)
    if not (ROOT/'build/mobile_patch.py').exists():return
    from mobile_patch import apply
    apply(base,stage,ROOT)

if __name__=='__main__':prepare()
