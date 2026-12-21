import json,re,subprocess,urllib.request,urllib.error
from pathlib import Path
name='riyue-tunnel-165.service'
def run_cf(*args):return subprocess.run(args,capture_output=True,text=True,timeout=15,check=True).stdout.strip()
def status():
 state=run_cf('systemctl','show',name,'-p','MainPID','-p','NRestarts','-p','ActiveState','-p','SubState','-p','UnitFileState','-p','LimitNOFILE','-p','DynamicUser','-p','ActiveEnterTimestamp').splitlines()
 journal=run_cf('journalctl','-u',name,'-n','100','-o','cat','--no-pager')
 reg=[dict(re.findall(r'\b(connIndex|location|protocol)=(\w+)',line)) for line in journal.splitlines() if 'Registered tunnel connection' in line]
 out={'unit':state,'registered':reg[-6:],'expected_tunnel':'1bb3ba46-188f-4246-a5a2-79ed2038093e' in journal,'error_count':sum(' ERR ' in l for l in journal.splitlines()),'categories':[s for s in ['Unauthorized','failed to dial','connection refused','no ingress rules','No ingress rules','DNS','timeout','failed to sufficiently increase receive buffer size','Failed to dial','context canceled','not authorized','QUIC handshake','certificate','failed to serve','Failed to serve','ERR Could'] if s in journal]}
 for route in ['ready','metrics']:
  try:
   with urllib.request.urlopen('http://127.0.0.1:20365/'+route,timeout=4) as r:
    txt=r.read(1024000).decode();out[route]=r.status
    if route=='metrics':out['ha']=re.findall('(?m)^cloudflared_tunnel_ha_connections ([0-9.]+)',txt)
  except urllib.error.HTTPError as e:out[route]=e.code
  except Exception as e:out[route]=type(e).__name__
 config=[line for line in journal.splitlines() if 'Updated to new configuration' in line]
 if config:
  out['last_config']={'tapi':'tapi.riyuexy.cc' in config[-1],'sapi':'sapi.riyuexy.cc' in config[-1],'loopback_443':'127.0.0.1:443' in config[-1],'http404':'http_status:404' in config[-1],'has_hosts':'hostname' in config[-1]}
 return out

if __name__=='__main__':
    print(json.dumps(status()))
