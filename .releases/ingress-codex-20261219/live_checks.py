"""Loopback HTTPS against the installed configuration, invalid authentication only."""
from release import ARCH,LOG,clock,snapshot,require,json,time
import ssl,socket,http.client,uuid
from concurrent.futures import ThreadPoolExecutor

def test_case(case):
    host = 'o2qudao.riyuexy.cc'
    path = '/v1/responses' if case=='resume' else '/responses'
    key = str(uuid.uuid4())
    n = 32 * 1024 * 1024 + 1024 if case=='spill' else 524288
    context = ssl.create_default_context()
    context.set_alpn_protocols(['http/1.1'])
    packet = ('POST '+path+' HTTP/1.1\r\nHost: '+host+'\r\nUser-Agent: Codex/riyue-ingress-verify\r\nContent-Type: application/json\r\nAuthorization: Bearer invalid-connectivity-diagnostic\r\nX-Client-Request-Id: '+key+'\r\nContent-Length: '+str(n)+'\r\n\r\n').encode()
    with socket.create_connection(('127.0.0.1',443),timeout=8) as raw, context.wrap_socket(raw,server_hostname=host) as sock:
        sock.settimeout(150)
        body = b'{"input":"'+b'0'*(n-12)+b'"}'
        assert len(body)==n
        t0=time.monotonic()
        sock.sendall(packet+body[:8192])
        if case=='resume':
            time.sleep(77)
        if case!='stall':
            sock.sendall(body[8192:])
        r=http.client.HTTPResponse(sock)
        r.begin()
        reply=r.read(4096)
        return dict(case=case,key=key,declared=n,sec=round(time.monotonic()-t0,3),code=r.status,
                    connection=r.headers.get_all('Connection'),cache=r.getheader('Cache-Control'),
                    stalled=b'upload_stalled' in reply)

def probe_live():
    old=json.loads((ARCH/'activation.json').read_bytes())
    require(snapshot()==old,'pre-probe drift')
    with ThreadPoolExecutor(max_workers=4) as pool:
        probes=list(pool.map(test_case,['normal','spill','resume','stall']))
    time.sleep(1)
    rows=[json.loads(x) for x in LOG.read_text().splitlines() if any(p['key'] in x for p in probes)]
    for p in probes:
        items=[x for x in rows if x['client']==p['key']]
        del p['key']
        p['matches']=len(items)
        if not items:continue
        p['entry']={k:v for k,v in items[0].items() if k not in ('id','app_id','client','ts','sub_client')}
    return dict(at=clock(),unchanged=old==snapshot(),probes=probes)

def assert_live(result):
    require(result['unchanged'], 'configuration drift')
    require([x['case'] for x in result['probes']]==['normal','spill','resume','stall'],'probes')
    for x in result['probes']:
        require(x['matches']==1,'probe correlation')
        r=x['entry']
        require(int(r['declared'])==x['declared'] and int(r['status'])==x['code'],'status or length')
        if x['case']=='stall':
            require(x['code']==408 and x['stalled'] and x['connection']==['close'] and x['cache']=='no-store','stall response')
            require(119<x['sec']<128 and r['upload']=='slow' and r['in_total']<x['declared'],'stall threshold')
            require(not any(r[k] for k in ('to_proxy','proxy_status','proxy_s','hop','header_s','connect_s','up_body','up_in')), 'unexpected forwarding')
        else:
            require(r['in_total']>=x['declared'] and x['code']==401 and r['proxy_status']=='401','not at auth')
            require(r['upload']==('' if x['case']=='spill' else 'full'),'incorrect classification')
            if x['case']=='resume':
                require(int(r['upload_ms'])>=77000, 'resumed too early')
