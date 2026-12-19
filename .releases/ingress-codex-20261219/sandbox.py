import os,socket,threading,time,hashlib,json,ssl,subprocess,http.server,http.client
from pathlib import Path
def setup(site,extra=''):
 cf="""user www www;
worker_processes 1;
pid /tmp/ng.pid;
error_log /tmp/err notice;
events { worker_connections 1024; }
http {
  lua_package_path "/www/server/nginx/lib/lua/?.lua;;";
  client_max_body_size 1024m;
  client_body_buffer_size 32m;
  client_body_timeout 180s;
  keepalive_timeout 60;
  tcp_nodelay on;
  sendfile on;
  tcp_nopush on;
  log_format check '$status $request_length $request_completion $ry_receive $upstream_status';
  access_log /tmp/access check;
  """+extra+"""
  server {
    listen 127.0.0.1:9898;
    listen 127.0.0.1:9899 ssl;
    ssl_certificate /tmp/cert.pem;
    ssl_certificate_key /tmp/key.pem;
    """+site+"""
  }
}
"""
 Path('/tmp/check.conf').write_text(cf)
 subprocess.run(['openssl','req','-config','/etc/ssl/openssl.cnf','-x509','-nodes','-newkey','rsa:2048','-days','1','-keyout','/tmp/key.pem','-out','/tmp/cert.pem','-subj','/CN=o2qudao.riyuexy.cc'],check=True, capture_output=True)
 cmd=['/www/server/nginx/sbin/nginx','-c','/tmp/check.conf']
 subprocess.run(cmd+['-t'],check=True)
 p=subprocess.Popen(cmd+['-g','daemon off;'])
 time.sleep(.18)
 return p

extra = diag + """
upstream subapi { server 127.0.0.1:9900; }
map $http_upgrade $riyue_ingress_connection { default upgrade; '' ''; }
"""
site='set $riyue_cors_origin "";\n'+ext+'\n'+proxy
