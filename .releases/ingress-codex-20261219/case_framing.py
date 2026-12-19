
import gzip
logpath=Path('/var/log/riyue-ingress/requests.log')
def logs():
 return list(map(json.loads,logpath.read_text().splitlines()))
event=[b': ping\r\n\r\n',b'event: response.output_text.delta\ndata: {"delta":"response.completed"}\n\n',b'eve',b'nt: response.complet',b'ed\r\ndat',b'a: {"response":1}\r\n',b'\r',b'\n']
wire=gzip.compress(b''.join(event))
cases={
 'main':(event,'completed'),
 'data':([b'data: {"type": "response.fa',b'iled","extra":"'+b'X'*500000+b'"}\n\n'],'failed'),
 'marker':([b'data: [DONE]\n\n'],'done_marker'),
 'missing':([b'data: {"type":"response.completed"}\n'],'unseen'),
 'empty':([b'event: response.completed\n\n'],'unseen'),
 'pseudo':([b'data: {"delta":"response.completed"}\n\n'],'unseen'),
 'cancel':([b'data: {"type":"response.cancelled"}\n\n'],'cancelled'),
 'truncated':([b'data: {"type":"response.incomplete"}\n\n'],'incomplete'),
  'compressed':([wire[:5],wire[5:20],wire[20:]],'encoded'),
 'untrusted':([b'data: [DONE]\n\n'],'encoded'),
 'json':([b'{}'],''),
 '400':([b'bad'],'')}
class SSE(http.server.BaseHTTPRequestHandler):
 protocol_version='HTTP/1.1'
 def do_POST(self):
  self.rfile.read(int(self.headers['Content-Length']))
  name=self.headers['Test']
  self.send_response(400 if name=='400' else 200)
  self.send_header('Content-Type','application/json' if name=='json' else 'text/event-stream; charset=utf-8')
  self.send_header('Transfer-Encoding','chunked')
  self.send_header('X-Request-Id','11111111-1111-1111-1111-111111111111')
  if name=='compressed': self.send_header('Content-Encoding','gzip')
  if name=='untrusted': self.send_header('Content-Encoding','other-format')
  self.send_header('X-Client-Request-ID','bad-id' if name=='untrusted' else '22222222-2222-2222-2222-222222222222')
  self.end_headers()
  for chunk in cases[name][0]:
   self.wfile.write(b'%X\r\n'%len(chunk)+chunk+b'\r\n');self.wfile.flush()
   if name in ('main','compressed'):time.sleep(.045)
  self.wfile.write(b'0\r\n\r\n');self.wfile.flush()
 def log_message(self,*a): pass
sv=http.server.ThreadingHTTPServer(('127.0.0.1',9900),SSE)
threading.Thread(target=sv.serve_forever,daemon=True).start()
p=setup(site,extra)
try:
 c=http.client.HTTPSConnection('127.0.0.1',9899,timeout=4,context=ssl._create_unverified_context())
 for name,(chunks,expected) in cases.items():
  start=time.monotonic()
  c.request('POST','/v1/responses',body=b'X'*300000,headers={'Host':'o2qudao.riyuexy.cc','User-Agent':'codex_cli_rs/1.0','Test':name})
  q=c.getresponse()
  a=q.read(10);first=time.monotonic()-start
  assert a+q.read()==b''.join(chunks)
  time.sleep(.012)
  r=logs()[-1]
  print(name,q.status,round(first*1000),r['upload'],r['first_ms'],r['terminal'],r['terminal_ms'],r['eof_ms'],r['complete'],bool(r['app_id']))
  assert r['terminal']==expected and r['upload']=='full'
  assert bool(r['sub_client'])==(name!='untrusted')
  if expected=='encoded':
   assert not r['terminal_ms'] and not r['work_ms'] and r['coding'] in ('other','gzip')
   assert int(r['first_ms'])<=int(r['last_ms'])<=int(r['eof_ms'])
  if name=='compressed':assert int(r['first_ms'])<int(r['last_ms'])<int(r['eof_ms']) and r['coding']=='gzip'
  if name=='main':assert first<.17 and 0<int(r["work_ms"])<230 and 245<int(r['terminal_ms'])<int(r['eof_ms'])
 c.close()
finally:
 p.terminate();p.wait(3)
 print([l for l in Path('/tmp/err').read_text().splitlines() if '[notice]' not in l][-4:])
