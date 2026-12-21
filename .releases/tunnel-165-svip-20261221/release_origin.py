"""Verify a fresh inventory and activate just the new tunnel-only vhost."""
from pathlib import Path
import sys,hashlib,json
sys.dont_write_bytecode=True
SRC=Path(__file__).resolve().parent
ROOT=SRC.parents[1]
REP=ROOT/'ops/reports/tunnel-165-svip-20261221'
sys.path.insert(0,str(ROOT/'ops/subms-workspace-20261204'))
import deploy9009 as d


def main(step):
    config=(SRC/'riyue-tunnel-165.conf').read_text('utf8').encode()
    rotate=(SRC/'tunnel-logrotate').read_text('utf8').encode()
    test=json.loads((REP/'isolation.json').read_text('utf8'))
    assert test['checks']['passed'] and test['sha256']==hashlib.sha256(config).hexdigest()
    old=(ROOT/'ops/relay-codex-20261219/release.py').read_text('utf8')
    code=old.split('def build(parts):',1)[0].replace('from render import render','')
    code+='\n'+(SRC/'origin.py').read_text('utf8')+'\nconfig='+repr(config)+'\nrotate='+repr(rotate)+'\n'
    if step=='preflight':code+='print(json.dumps(clean_summary(pre())))'
    elif step=='apply':
        previous=json.loads((REP/'origin-preflight.json').read_text('utf8'))
        code+='fingerprint='+repr(previous['fingerprint'])+'\nprint(json.dumps(apply_ingress()))'
    elif step=='verify':code+="print(json.dumps(clean_summary(validate(json.loads((ARCH/'before.json').read_text())))))"
    else:raise ValueError('unknown action')
    compile(code,'tunnel-origin','exec')
    c=d.connect()
    try:r=d.read(c,code,80)
    finally:c.close()
    (REP/('origin-'+step+'.json')).write_text(json.dumps(r,indent=2)+'\n')
    print(json.dumps({k:v for k,v in r.items() if k not in ('temp_modes','identity')}))


if __name__=='__main__':main(sys.argv[1])
