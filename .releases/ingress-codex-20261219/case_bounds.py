
from concurrent.futures import ThreadPoolExecutor
from collections import Counter
import uuid
seen=Counter()
class Echo(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        b=self.rfile.read(int(self.headers['Content-Length']))
        seen[self.headers['X-Client-Request-Id']]+=1
        if self.headers['Test']=='long':time.sleep(1.45)
        self.send_response(200)
        self.send_header('Content-Type','application/octet-stream')
        self.end_headers()
        self.wfile.write(hashlib.sha256(b).digest())
    def log_message(self,*a):pass
class Pool(http.server.ThreadingHTTPServer):
    request_queue_size=96
sv=Pool(('127.0.0.1',9900),Echo)
threading.Thread(target=sv.serve_forever,daemon=True).start()
ctx=ssl._create_unverified_context()
key='o2qudao.riyuexy.cc'
def req(case):
    k=str(uuid.uuid4())
    n={'small':262143,'lower':262144,'upper':8388608,'huge':8388609}.get(case,860000)
    b=b'v'*n
    h='api.riyuexy.cc' if case=='host' else key
    agent='example/1' if case=='ua' else 'Codex Desktop/1'
    path={'compact':'/responses/compact','other':'/v1/models','v1':'/v1/responses'}.get(case,'/responses')
    length='Transfer-Encoding: chunked' if case=='chunk' else 'Content-Length: '+str(n)
    if case=='upgrade':length+='\r\nUpgrade: websocket'
    head=(f'POST {path} HTTP/1.1\r\nHost: {h}\r\nUser-Agent: {agent}\r\n{length}\r\nTest: {case}\r\n'
          f'X-Client-Request-Id: {k}\r\nConnection: keep-alive\r\n\r\n').encode()
    with ctx.wrap_socket(socket.create_connection(('127.0.0.1',9899),timeout=6),server_hostname=h) as s:
        if case=='chunk': b=b'%X\r\n'%n+b+b'\r\n0\r\n\r\n'
        t=time.monotonic()
        s.sendall(head+b[:1500])
        if case=='abort':return k
        elif case=='stall':pass
        elif case=='trickle':
            for i in range(1,9):
                time.sleep(.10)
                s.sendall(b'x'*15000)
        elif case=='progress':
            time.sleep(.38);s.sendall(b[1500:330000]);time.sleep(.83);s.sendall(b[330000:])
        elif case=='second':
            time.sleep(.77);s.sendall(b[1500:330000]);time.sleep(.60);s.sendall(b[330000:])
        else:
            if case in ['small','huge','ua','host','compact','other','chunk','upgrade']:time.sleep(1.28)
            s.sendall(b[1500:])
        q=http.client.HTTPResponse(s);q.begin()
        data=q.read()
        if case in ['stall','trickle']:
            assert q.status==408 and json.loads(data)['error']['code']=='upload_stalled'
            assert q.headers.get_all('Connection')==['close']
            assert .92<time.monotonic()-t<2.5
            try:
                s.sendall(head+b)
                assert s.recv(1)==b''
            except OSError:pass
            assert seen[k]==0
        else:
            assert q.status==200,(case,q.status)
            assert data==hashlib.sha256(b'v'*n).digest(),case
            assert seen[k]==1
        return k

p=setup(site,extra)
def wid():return Path('/proc/'+str(p.pid)+'/task/'+str(p.pid)+'/children').read_text().strip()
try:
    w=wid()
    cases=['small','huge','ua','host','compact','other','chunk','upgrade','normal','v1','lower','upper','long','progress','second','abort']+['stall','trickle']*8+['normal']*32
    with ThreadPoolExecutor(max_workers=18) as pool:
        ids=list(pool.map(req,cases))
    time.sleep(.32)
    log=Path('/var/log/riyue-ingress/requests.log').read_text()
    rec={row['client']:row for row in map(json.loads,log.splitlines())}
    for case,k in zip(cases,ids):
        if case in ['stall','trickle']:
            assert rec[k]['upload']=='slow' and not rec[k]['proxy_status'] and not seen[k]
        elif case=='abort':assert not seen[k]
        elif case in ['host','other','compact']:assert k not in rec
        elif case in ['small','huge','ua','chunk','upgrade']:assert rec[k]['upload']=='',case
        else:assert rec[k]['upload']=='full' and seen[k]==1
    assert w==wid()
    print('requests',len(cases),'upstreams',sum(seen.values()),'upload states',Counter(x['upload'] for x in rec.values()),'worker stable',bool(w))
finally:
    p.terminate();p.wait(3)
    errors=[l for l in Path('/tmp/err').read_text().splitlines() if '[notice]' not in l]
    print(errors[-3:])
    assert not errors
