import sys,hashlib,json
from pathlib import Path
sys.dont_write_bytecode=True
ROOT=Path(__file__).resolve().parents[2]
SRC=Path(__file__).resolve().parent
REP=ROOT/'ops/reports/tunnel-165-svip-20261221'
sys.path.insert(0,str(ROOT/'ops/subms-workspace-20261204'))
import deploy9009 as d
old=ROOT/'ops/relay-codex-20261219'
config=(SRC/'riyue-tunnel-165.conf').read_text('utf-8')
code=(old/'fixture.py').read_text('utf-8').split('import tarfile,io,subprocess',1)[1].split('def tests(which)',1)[0]
code='import tarfile,io,subprocess'+code.replace('local/riyue-edge-stream:20261219-test','local/riyue-cf-tunnel:20261221-svip').replace('riyue-edge-stream=20261219-stage','riyue-cf-tunnel=20261221-svip')
code+= """
def checksum(path):return hashlib.sha256(path.read_bytes()).hexdigest()
def fetch(args):return subprocess.check_output(args,stderr=subprocess.DEVNULL,timeout=12).decode().strip()
image=make_image()
try:
    result=isolated(fixture,55)
finally:
    assert not fetch(['docker','ps','-aq','--filter','ancestor='+image['image']])
    assert fetch(['docker','image','inspect','-f','{{.Id}}',TAG])==image['image']
    assert ev(['docker','image','rm',TAG]).returncode==0
print(json.dumps(dict(result=result,image=image,removed=True)))
"""
fixture='conf='+repr(config)+'\n'+(SRC/'fixture.py').read_text('utf8')
client=d.connect()
try:
    data=d.read(client,'fixture='+repr(fixture)+'\n'+code,120)
finally:client.close()
print(json.dumps(data))
if data['result']['rc']!=0:raise RuntimeError('isolated checks failed')
checks=json.loads(data['result']['out']);assert checks['passed']
(REP/'isolation.json').write_text(json.dumps(dict(checks=checks,removed=data['removed'],image=data['image'],sha256=hashlib.sha256(config.encode()).hexdigest()),indent=2)+'\n')
