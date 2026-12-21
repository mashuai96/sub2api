"""One-time guarded loopback ingress. Load with the existing read-only Nginx helpers."""
import http.client,ssl,socket
SVC=VHOST/'riyue-tunnel-165.conf'
ROT=Path('/etc/logrotate.d/riyue-tunnel-165')
TRACK=Path('/var/log/riyue-ingress/tunnel-165.log')
ARCH=Path('/opt/riyue-tunnel-165/ingress')
NAMES=['sub-ms-9009','sub-ms-9010','sub2api-40000','safeline-tengine','riyue-acx-internal-18083','acx-app','acx-app-29007']

def pre():
    b=snapshot()
    require(b['current']==AFTER,'unverified proxy files')
    for key in [BIN,MAIN,SITE]:require(b['other'][str(key)]==STABLE[str(key)],'changed host')
    for p in (SVC,ROT,TRACK,ARCH):require(p.resolve()==p and not os.path.lexists(p),'occupied location')
    require(not fetch(['ss','-lntH','sport = :18443']),'existing listener')
    require(classify(TRACK.parent)==[0,0,0o700],'log directory')
    require(fetch(['systemctl','is-active','riyue-tunnel-165.service'])=='active','connector')
    return b

def clean_summary(b):
    return dict(at=clock(),master=b['master'],temp_modes=b['temps'],worker_counts={k:len(v) for k,v in b['workers'].items()},
      fingerprint=digest(json.dumps(b,sort_keys=True).encode()),existing_files=len(b['other']))

def test_api(port,path,expected,length=0,forward=True):
    h='sapi.riyuexy.cc'
    con=http.client.HTTPSConnection(h,port,timeout=18)
    con.sock=ssl.create_default_context().wrap_socket(socket.create_connection(('127.0.0.1',port),timeout=6),server_hostname=h)
    headers={'Host':h,'User-Agent':'Riyue-Tunnel-Diagnostic/1','Authorization':'Bearer invalid-unauthorized-tunnel-diagnostic','Content-Type':'application/json'}
    if forward:headers.update({'CF-Connecting-IP':'192.0.2.47','CF-Ray':'0123456789abcdef-HKG'})
    body=b'{"input":"'+b'0'*(length-12)+b'"}' if length else None
    try:
        con.request('POST' if length else 'GET',path,body,headers)
        resp=con.getresponse();resp.read(2048)
        require(resp.status==expected,'unexpected probe status '+str(resp.status))
        return {'code':resp.status,'path':path,'bytes':length}
    finally:con.close()

def validate(before):
    b=snapshot()
    expected={**before['other'],str(SVC):digest(config)}
    require(b['master']==before['master'] and b['temps']==before['temps'],'master or permissions')
    require(b['containers']==before['containers'] and b['current']==before['current'] and b['other']==expected,'unexpected changes')
    require(classify(SVC)==[0,0,0o600] and classify(TRACK)==[0,0,0o600] and checksum(ROT)==digest(rotate),'file permissions or drift')
    endpoints=fetch(['ss','-lntH','sport = :18443']).splitlines()
    require(len(endpoints)==1 and endpoints[0].split()[3]=='127.0.0.1:18443','listener address')
    return b

def apply_ingress():
    old=pre()
    require(clean_summary(old)['fingerprint']==fingerprint,'baseline changed')
    check_live(old)
    ARCH.mkdir(mode=0o700)
    record('before.json',old)
    save_private(ARCH/'tunnel.conf',config)
    save_private(ARCH/'rotate.conf',rotate)
    added=[];sent=False
    try:
        for p,s in ((TRACK,b''),(ROT,rotate),(SVC,config)):
            save_private(p,s);added.append((p,s))
        cmd=subprocess.run(['logrotate','-d',str(ROT)],capture_output=True,timeout=10)
        require(cmd.returncode==0,'logrotate syntax')
        candidate={**old,'other':{**old['other'],str(SVC):digest(config)}}
        check_live(candidate)
        os.kill(old['master'],signal.SIGHUP);sent=True
        changed_workers(candidate)
        validate(old)
        checks=[test_api(18443,'/v1/models',400,forward=False),test_api(18443,'/v1/models',401),
            test_api(18443,'/v1/responses',401,33*1024*1024+1024),test_api(443,'/v1/models',401,forward=False)]
        with TRACK.open() as f:events=[json.loads(line) for line in f if '0123456789abcdef-HKG' in line]
        require(any(e['in']>33554432 and e['status']==401 and e['hop'] in ['18081','18082','18079'] for e in events),'large request did not reach authentication')
        final=validate(old)
        evidence={'verified':True,'identity':clean_summary(final),'checks':checks,'log_status':[e['status'] for e in events],'upstream':[e['hop'] for e in events],
            'rollback_dir':str(ARCH),'conf_sha':checksum(SVC),'rotation_sha':checksum(ROT)}
        record('deployed.json',evidence)
        return evidence
    except BaseException:
        for p,s in reversed(added):
            if p!=TRACK and p.is_file() and not p.is_symlink() and checksum(p)==digest(s):p.unlink()
        b=snapshot()
        require(b['master']==old['master'] and b['other']==old['other'] and b['current']==old['current'],'independent edit')
        check_live(b)
        if sent:
            os.kill(b['master'],signal.SIGHUP)
            changed_workers(b)
        raise
