"""Exercise the exact ingress config inside a disposable loopback-only namespace."""
from pathlib import Path
import json
import subprocess
import uuid

CFG = Path(__file__).resolve().with_name('haproxy.cfg')
LABEL = 'subms-readyz-test-' + uuid.uuid4().hex[:12]
IMAGE = 'haproxy:3.2-alpine'

def docker(*args, data=None):
    p = subprocess.run(['docker', *args], input=data, text=True, capture_output=True, timeout=65)
    if p.returncode:
        raise RuntimeError((p.stdout + p.stderr)[-1600:])
    return p.stdout.strip()

SERVERS = r'''
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json,threading,time,pathlib
class Handler(BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'
    def log_message(self,*args):pass
    def do_GET(self):
        port=self.server.server_port
        code=200
        if self.path=='/readyz':
            assert self.headers.get('Host')=='riyuexy.cc'
            code=503 if pathlib.Path('/tmp/down'+str(port)).exists() else 200
            data=b'{"status":"ready"}\n' if code==200 else b'{"status":"unavailable"}'
            if pathlib.Path('/tmp/challenge'+str(port)).exists():data=b'<html>Challenge</html>'
        elif self.path=='/stream':
            self.send_response(200);self.send_header('Content-Type','text/event-stream');self.send_header('Connection','close');self.end_headers()
            self.wfile.write(b'data: first\n\n');self.wfile.flush()
            for _ in range(175):
                if pathlib.Path('/tmp/finish').exists():break
                time.sleep(.1)
            self.wfile.write(b'data: last\n\n');self.wfile.flush();self.close_connection=True;return
        else:
            data=json.dumps([port,self.headers.get('Host'),self.headers.get('X-Forwarded-For')]).encode()
        self.send_response(code);self.send_header('Content-Length',str(len(data)));self.end_headers();self.wfile.write(data)
    def do_POST(self):
        self.rfile.read(int(self.headers['Content-Length']))
        with open('/tmp/posts','a') as f:f.write(str(self.server.server_port)+'\n')
        self.close_connection=True
for p in (18081,18079):
    h=ThreadingHTTPServer(('127.0.0.1',p),Handler)
    threading.Thread(target=h.serve_forever,daemon=True).start()
threading.Event().wait()
'''

PROBE = r'''
import http.client,json,pathlib,time
def client():return http.client.HTTPConnection('127.0.0.1',18082,timeout=10)
hdr={'Host':'api.riyuexy.cc','X-Forwarded-For':'192.0.2.19'}
def wait(expected):
    t=time.monotonic()
    while time.monotonic()-t<12:
        c=client()
        try:
            c.request('GET','/probe',headers=hdr);r=c.getresponse();data=r.read()
            if r.status==200:
                port,host,xff=json.loads(data);assert (host,xff)==('api.riyuexy.cc','192.0.2.19')
                if port==expected:return round(time.monotonic()-t,2)
            elif r.status==expected:return round(time.monotonic()-t,2)
        except ConnectionRefusedError:pass
        finally:c.close()
        time.sleep(.15)
    raise AssertionError(('path change timeout',expected))
res={'initial':wait(18081)}
time.sleep(1.1)
c=client();c.request('POST','/submit',b'test',hdr)
try:
    r=c.getresponse();assert r.status in (502,503,504);r.read()
except http.client.RemoteDisconnected:pass
finally:c.close()
assert pathlib.Path('/tmp/posts').read_text().splitlines()==['18081']
stream=client();stream.request('GET','/stream',headers=hdr);r=stream.getresponse()
assert r.status==200 and r.readline()==b'data: first\n'
down=pathlib.Path('/tmp/down18081');down.touch();res['primary_down_to_backup']=wait(18079)
pathlib.Path('/tmp/finish').touch();assert r.read()==b'\ndata: last\n\n';stream.close()
challenge=pathlib.Path('/tmp/challenge18079');challenge.touch();res['no_ready_nodes_503']=wait(503)
down.unlink();res['primary_restored']=wait(18081)
challenge.unlink();time.sleep(5);assert wait(18081)<1
down.touch();res['second_failover']=wait(18079);down.unlink();res['automatic_failback']=wait(18081)
print(json.dumps({'passed':True,'seconds':res,'sse_continued':True,'post_attempts':1,'forwarded_headers_preserved':True,'fake_ready_page_rejected':True}))
'''

def main():
    ids=[]
    def start(*args):
        cid=docker('run','-d','--pull=never','--label','subms.fixture='+LABEL,'--read-only','--cap-drop','ALL','--security-opt','no-new-privileges:true','--tmpfs','/tmp:rw,noexec,nosuid,nodev,mode=1777,size=8m',*args)
        ids.append(cid)
        return cid
    try:
        fixture=start('--network','none','python:3.12-slim','python','-Bu','-c',SERVERS)
        proxy=start('--network','container:'+fixture,'--mount','type=bind,src='+str(CFG)+',dst=/usr/local/etc/haproxy/haproxy.cfg,readonly',IMAGE)
        try:
            print(docker('exec',proxy,'haproxy','-v').splitlines()[0],flush=True)
            print(docker('exec','-i',fixture,'python','-B','-',data=PROBE),flush=True)
        except Exception:
            print(docker('logs','--tail','20',proxy),flush=True)
            raise
    finally:
        for cid in reversed(ids):
            info=json.loads(docker('inspect',cid))[0]
            assert info['Id']==cid and info['Config']['Labels']['subms.fixture']==LABEL
            if info['State']['Running']:docker('stop','-t','3',cid)
            docker('rm',cid)

if __name__=='__main__':main()
