
from concurrent.futures import ThreadPoolExecutor
from collections import Counter
import uuid
seen=Counter()
class Echo(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        b=self.rfile.read(int(self.headers['Content-Length']))
        seen[self.headers['X-Client-Request-Id']]+=1
        if self.headers['Test']=='long':time.sleep(127)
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
    with ctx.wrap_socket(socket.create_connection(('127.0.0.1',9899),timeout=145),server_hostname=h) as s:
        if case=='chunk': b=b'%X\r\n'%n+b+b'\r\n0\r\n\r\n'
        t=time.monotonic()
        s.sendall(head+b[:1500])
        if case=='abort':return k
        elif case=='stall':pass
        elif case=='trickle':
            for i in range(1,20):
                time.sleep(5.6)
                s.sendall(b'x'*15000)
        elif case=='progress':
            time.sleep(57);s.sendall(b[1500:330000]);time.sleep(70);s.sendall(b[330000:])
        elif case=='second':
            time.sleep(84);s.sendall(b[1500:330000]);time.sleep(42);s.sendall(b[330000:])
        else:
            if case in ['small','huge','ua','host','compact','other','chunk','upgrade']:time.sleep(1.28)
            s.sendall(b[1500:])
        q=http.client.HTTPResponse(s);q.begin()
        data=q.read()
        if case in ['stall','trickle']:
            assert q.status==408 and json.loads(data)['error']['code']=='upload_stalled'
            assert q.headers.get_all('Connection')==['close']
            assert 119<time.monotonic()-t<126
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
try:
    tests=['long','stall','progress','second','trickle']
    with ThreadPoolExecutor(max_workers=5) as pool:
        ids=list(pool.map(req,tests))
    rows={x['client']:x for x in map(json.loads,Path('/var/log/riyue-ingress/requests.log').read_text().splitlines())}
    print([(case,rows[k]['status'],rows[k]['upload'],rows[k]['total_s'],rows[k]['proxy_status'],seen[k]) for case,k in zip(tests,ids)])
    assert not [l for l in Path('/tmp/err').read_text().splitlines() if '[notice]' not in l]
finally:
    p.terminate();p.wait(3)
