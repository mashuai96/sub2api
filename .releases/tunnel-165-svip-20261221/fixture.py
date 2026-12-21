"""Run inside the disposable, network-isolated copy of the host Nginx binary."""
from pathlib import Path
import json,hashlib,ssl,http.client,subprocess,http.server,time,threading,os,socket
ng=Path('/www/server/nginx/sbin/nginx')
cert=Path('/www/server/panel/vhost/cert/api.riyuexy.cc');cert.mkdir(parents=True)
subprocess.run(['openssl','req','-config','/etc/ssl/openssl.cnf','-x509','-nodes','-newkey','rsa:2048','-days','1','-keyout',str(cert/'privkey.pem'),'-out',str(cert/'fullchain.pem'),'-subj','/CN=svipapi.riyuexy.cc','-addext','subjectAltName=DNS:svipapi.riyuexy.cc'],check=True,capture_output=True)
geo=Path('/etc/riyue-geo-access/nginx');geo.mkdir(parents=True)
(geo/'server.conf').write_text('if ($remote_addr = 192.0.2.8) {return 403;}')
config='''user www www;
worker_processes 1;
pid /tmp/pid;
error_log /tmp/error notice;
events {worker_connections 1024;}
http {
    lua_package_path "/www/server/nginx/lib/lua/?.lua;;";
    map $http_upgrade $riyue_ingress_connection {default upgrade; '' '';}
    map $uri $ry_upload_route {default responses;}
    map $upstream_addr $ry_hop {default local;}
    map $upstream_http_x_request_id $ry_hop_id {default mock;}
    upstream subapi {server 127.0.0.1:19090;}
''' + conf + '\n}\n'
Path('/tmp/nginx.conf').write_text(config)
cmd=[str(ng),'-c','/tmp/nginx.conf']
subprocess.run(cmd+['-t'],check=True)
server=subprocess.Popen(cmd+['-g','daemon off;'])
first=b'data: {"type":"response.created"}\n\n';last=b'data: {"type":"response.completed"}\n\n'
seen=[]
class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self,*args):pass
    def do_POST(self):
        h=self.headers
        body=self.rfile.read(int(h.get('Content-Length','0')))
        seen.append([h.get(i,'') for i in ['Host','X-Real-IP','X-Forwarded-For','CF-Connecting-IP','X-Forwarded-Port','X-Forwarded-Proto']]+[len(body)])
        self.send_response(200);self.send_header('Content-Type','text/event-stream');self.end_headers()
        self.wfile.write(first);self.wfile.flush();time.sleep(1.25)
        self.wfile.write(last);self.wfile.flush()
up=http.server.ThreadingHTTPServer(('127.0.0.1',19090),Handler)
threading.Thread(target=up.serve_forever,daemon=True).start()
context=ssl.create_default_context(cafile=str(cert/'fullchain.pem'))
context.set_alpn_protocols(['http/1.1'])
host='svipapi.riyuexy.cc'
ray='ab1234567890cdef-HKG'
def check(path,ip,expect,hostname=host,size=12):
    c=http.client.HTTPSConnection(host,18443,context=context,timeout=7)
    c.sock=context.wrap_socket(socket.create_connection(('127.0.0.1',18443),timeout=4),server_hostname=host)
    headers={'Host':hostname,'CF-Ray':ray,'X-Real-IP':'192.0.2.255','X-Forwarded-For':'192.0.2.255'}
    if ip:headers['CF-Connecting-IP']=ip
    t=time.monotonic();c.request('POST',path,body=b'A'*size,headers=headers);res=c.getresponse();assert res.status==expect,(res.status,expect)
    if expect==200:
        assert res.read(len(first))==first and time.monotonic()-t<1.10
        assert res.read()==last and time.monotonic()-t>=1.20
        assert seen[-1]==[host,ip,ip,ip,'443','https',size]
    c.close()
try:
    time.sleep(.3)
    check('/v1/responses',None,400)
    check('/v1/responses','invalid',400)
    check('/v1/responses','192.0.2.8',403)
    check('/v1/responses','192.0.2.1',421,'example.test')
    check('/v1/models','192.0.2.1',421,'sapi.riyuexy.cc')
    check('/admin','192.0.2.1',404)
    check('/v1/responses','192.0.2.1',200,size=33*1024*1024+1024)
    check('/responses','2001:db8::1',200)
    assert len(seen)==2
    time.sleep(.10)
    logs=[json.loads(x) for x in Path('/var/log/riyue-ingress/tunnel-165.log').read_text().splitlines()]
    assert len(logs)==8 and all(x['ray']==ray for x in logs)
    print(json.dumps({'passed':True,'checks':len(logs),'upstream_dispatches':len(seen),'large_body':seen[0][-1],'v4_v6':True,'sse_before_eof':True,'geo':True,'host':True,'ray':True}))
finally:
    server.terminate();server.wait(timeout=6);up.shutdown()
