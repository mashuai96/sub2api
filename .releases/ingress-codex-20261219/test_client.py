"""Exercise only a disposable loopback Codex provider; takes a local client executable."""
import os,subprocess,sys
exe=os.path.abspath(sys.argv[1])
import tempfile,threading,time,http.server,hashlib
class Stub(http.server.BaseHTTPRequestHandler):
 protocol_version='HTTP/1.1'
 def log_message(self,*a):pass
 def do_POST(self):
  n=int(self.headers.get('content-length',0))
  data=self.rfile.read(min(16000,n) if not seen else n)
  if not seen:time.sleep(.30)
  seen.append((self.path.split('?')[0],round(time.monotonic()-st,2),(n,len(data)),self.client_address[1]))
  if len(seen)==1:
   status=first
   body=b'{"error":{"type":"request_timeout","code":"upload_stalled","message":"Upload stalled before forwarding."}}'
   typ='application/json'
  else:
   status=200
   body=b'event: response.created\ndata: {"type":"response.created","response":{"id":"resp_demo"}}\n\nevent: response.output_item.done\ndata: {"type":"response.output_item.done","item":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"READY"}]}}\n\nevent: response.completed\ndata: {"type":"response.completed","response":{"id":"resp_demo","status":"completed","output":[]}}\n\n'
   typ='text/event-stream'
  self.send_response(status)
  self.send_header('Content-Type',typ)
  self.send_header('Content-Length',str(len(body)))
  self.send_header('Connection','close')
  self.end_headers()
  self.wfile.write(body);self.wfile.flush();self.close_connection=True
  if status!=200:
   import socket
   self.connection.shutdown(socket.SHUT_WR)
   self.connection.settimeout(3)
   try:
    while self.rfile.read(16384):pass
   except OSError:pass
server=http.server.ThreadingHTTPServer(('127.0.0.1',0),Stub)
threading.Thread(target=server.serve_forever,daemon=True).start()
for first in (408,):
 with tempfile.TemporaryDirectory(prefix='riyue-edge-retry-') as wd:
  seen=[]
  env={k:v for k,v in os.environ.items() if k.upper() in ('USERPROFILE','SYSTEMROOT','WINDIR','TMP','TEMP','APPDATA','LOCALAPPDATA','COMSPEC','PATH','PROGRAMFILES','PROGRAMDATA','PATHEXT','SYSTEMDRIVE')}
  env.update(CODEX_HOME=wd,NO_PROXY='127.0.0.1,localhost',HTTP_PROXY='http://127.0.0.1:1',HTTPS_PROXY='http://127.0.0.1:1',TEST_RY_KEY='invalid-local-demo')
  opt=['model_provider="edge_fixture"','model="gpt-5"','model_providers.edge_fixture.name="edge_fixture"','model_providers.edge_fixture.wire_api="responses"','model_providers.edge_fixture.base_url="http://127.0.0.1:'+str(server.server_port)+'/v1"','model_providers.edge_fixture.env_key="TEST_RY_KEY"','model_providers.edge_fixture.requires_openai_auth=false','check_for_update_on_startup=false','analytics.enabled=false']
  st=time.monotonic()
  result=subprocess.run([exe,'exec','--ephemeral','--no-subagents','--skip-git-repo-check','--sandbox','read-only','--ignore-user-config','--ignore-rules',*[y for o in opt for y in ('-c',o)],'-'],input=b'Only reply READY. Data '+'测试'.encode()*442000,cwd=wd,env=env,timeout=25,capture_output=True)
  assert result.returncode==0 and b'READY' in result.stdout and len(seen)==2
  assert seen[0][2][0]>seen[0][2][1]==16000 and seen[1][2][0]==seen[1][2][1]
  assert seen[0][3]!=seen[1][3]
  print(first,result.returncode,seen,'ok')
server.shutdown()
