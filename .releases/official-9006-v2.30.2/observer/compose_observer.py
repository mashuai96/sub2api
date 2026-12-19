"""Read-only adapter for a fixed pair of Compose slots on a single host.

The privileged sampler never parses HTTP. Its only input from the unprivileged
socket process is a coalesced wake-up byte. Neither process accepts commands,
host names, paths, credentials or maintenance actions from the application.
"""
import collections
import http.client
import http.server
import json
import os
from pathlib import Path
import re
import select
import shutil
import socket
import socketserver
import subprocess
import time

PORTS = (9006, 9007)
SOCKET = Path('/var/lib/sub-official-9006-observer/socket/controller.sock')
INTERVAL = 15
STALE = 60


def docker(*args, extra_env=None):
    result = subprocess.run(['/usr/bin/docker', *args], check=True, timeout=4,
                            env={'PATH': '/usr/bin:/bin', **(extra_env or {})},
                            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    return result.stdout.decode('utf-8', 'replace').strip()


def probe(port):
    sample = {'health': False, 'ready': False, 'active_requests': None,
              'traffic_control': False, 'sampled_at': time.time()}
    start = time.monotonic()
    for path, field in [('/health', 'health'), ('/readyz', 'ready')]:
        conn = http.client.HTTPConnection('127.0.0.1', port, timeout=1.5)
        try:
            conn.request('GET', path)
            res = conn.getresponse()
            sample[field] = res.status == 200
            if field == 'health' and sample[field]:
                active = res.getheader('X-Sub2API-Active-Requests', '')
                if re.fullmatch(r'[0-9]{1,12}', active):
                    sample['active_requests'] = int(active)
                sample['capability'] = res.getheader('X-Sub2API-Traffic-Control') == '1'
                sample['maintenance'] = res.getheader('X-Sub2API-Maintenance') == 'true'
        except (OSError, http.client.HTTPException):
            pass
        finally:
            conn.close()
    sample['http_ms'] = round((time.monotonic() - start) * 1000, 2)
    return sample


def completions(lines, capped=False):
    requests = errors = 0
    for line in lines:
        if 'http request completed' not in line:
            continue
        try:
            data = json.loads(line[line.index('{'):])
            if not isinstance(data, dict) or not str(data.get('path', '')).startswith(('/v1/', '/responses', '/messages')):
                continue
            errors += int(data.get('status_code', 0)) >= 400
            requests += 1
        except (ValueError, TypeError, OverflowError, RecursionError):
            continue
    return {'available': True, 'truncated': capped or len(lines) >= 10000,
            'requests': requests, 'errors': errors, 'qps': requests / 60, 'window_seconds': 60}


def traffic(name):
    # Consume at most 8 MiB, never retain or return a log line or arbitrary field.
    with subprocess.Popen(['/usr/bin/docker', 'logs', '--since', '60s', '--tail', '10000', name],
                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT) as proc:
        try:
            deadline = time.monotonic() + 4
            buf = bytearray()
            while len(buf) < 8 << 20:
                if not select.select([proc.stdout], [], [], max(0, deadline - time.monotonic()))[0]:
                    return {'available': False}
                block = os.read(proc.stdout.fileno(), 65536)
                if not block:
                    if proc.wait(timeout=1):
                        return {'available': False}
                    return completions(buf.decode('utf-8', 'replace').splitlines())
                buf.extend(block)
            return completions(buf.decode('utf-8', 'replace').splitlines()[:-1], True)
        finally:
            if proc.poll() is None:
                proc.kill()


def dependencies(redis_auth):
    result = {'database': {'ok': False}, 'redis': {'ok': False}}
    try:
        start = time.monotonic()
        query = """SELECT json_build_object('role',CASE WHEN pg_is_in_recovery() THEN 'replica' ELSE 'primary' END,
          'connections',count(*),'active',count(*) FILTER(WHERE state='active'),
          'lock_waiting',count(*) FILTER(WHERE wait_event_type='Lock'))
          FROM pg_stat_activity WHERE datname=current_database()"""
        db = json.loads(docker('exec', '-e', 'PGOPTIONS=-c default_transaction_read_only=on -c statement_timeout=1500',
                               'subms-postgres-local', 'psql', '-XqAt', '-v', 'ON_ERROR_STOP=1',
                               '-U', 'sub2api', '-d', 'sub2api', '-c', query))
        result['database'] = {'ok': True, 'ms': round(1000 * (time.monotonic() - start), 2), **db}
    except (ValueError, OSError, subprocess.SubprocessError):
        pass
    try:
        start = time.monotonic()
        raw = docker('exec', '-e', 'REDISCLI_AUTH', 'subms-redis-local', 'redis-cli', '--raw',
                     '--tls', '--cacert', '/tls/ca.crt', '-h', 'subms-redis', '-p', '6380', 'INFO',
                     extra_env={'REDISCLI_AUTH': redis_auth})
        counters = dict(line.split(':', 1) for line in raw.splitlines() if ':' in line)
        keys = ('connected_clients', 'blocked_clients', 'used_memory', 'maxmemory', 'keyspace_hits',
                'keyspace_misses', 'evicted_keys', 'instantaneous_ops_per_sec')
        if counters.get('role') in ('master', 'slave', 'replica') and 'used_memory' in counters:
            result['redis'] = {'ok': True, 'ms': round(1000 * (time.monotonic() - start), 2),
                               'role': counters['role'], **{k: int(counters[k]) for k in keys if counters.get(k, '').isdigit()}}
    except (ValueError, OSError, subprocess.SubprocessError):
        pass
    return result


def process_sample(pid, previous, sample):
    proc = Path('/proc') / str(pid)
    if not pid or (proc / 'comm').read_text().strip() != 'sub2api':
        raise ValueError('unverified process')
    ticks = (proc / 'stat').read_text().rsplit(')', 1)[1].split()
    cpu = (int(ticks[11]) + int(ticks[12])) / os.sysconf('SC_CLK_TCK')
    sample['process_memory_bytes'] = int(re.search(r'^VmRSS:\s+(\d+)', (proc / 'status').read_text(), re.M)[1]) * 1024
    net = [line.split(':', 1)[1].split() for line in (proc / 'net/dev').read_text().splitlines()
           if ':' in line and not line.strip().startswith('lo:')]
    counters = (cpu, sum(int(row[0]) for row in net), sum(int(row[8]) for row in net))
    stamp = time.monotonic()
    identity = (pid, ticks[19])
    if previous and previous[0] == identity and stamp > previous[1]:
        for field, value, last, factor in zip(('process_cpu_percent', 'receive_bytes_per_second', 'send_bytes_per_second'),
                                               counters, previous[2], (100, 1, 1)):
            if value >= last:
                sample[field] = round((value - last) * factor / (stamp - previous[1]), 2)
    return identity, stamp, counters


def snapshot(previous, history):
    rows, dependencies_by_slot = [], {}
    disk = shutil.disk_usage('/var/lib/docker')
    for port in PORTS:
        name = 'sub2api-' + str(port)
        sample = probe(port)
        node = {'id': name, 'name': 'Sub2API · ' + str(port), 'role': 'full', 'stale': True, 'telemetry': sample}
        rows.append(node)
        try:
            data = json.loads(docker('inspect', '--type', 'container', name))[0]
            config = data['Config']
            labels = config['Labels']
            env = dict(s.split('=', 1) for s in config['Env'] if '=' in s)
            if not data['State']['Running'] or labels.get('org.opencontainers.image.source') != 'https://github.com/ranxi2001/sub2api' or data['Name'] != '/' + name or not any(
                    x['HostIp'] == '127.0.0.1' and x['HostPort'] == str(port)
                    for x in data['HostConfig']['PortBindings']['8080/tcp']):
                continue
            mode = env['RUNTIME_SCHEDULER_SNAPSHOT_MODE']
            if mode not in ('reader', 'writer') or env.get('RUNTIME_ROLE', 'full') != 'full':
                continue
            node['region'] = 'Compose / ' + mode
            sample.update(version=labels['org.opencontainers.image.version'][:64],
                          commit=labels['org.opencontainers.image.revision'][:40],
                          disk_free_bytes=disk.free, disk_total_bytes=disk.total)
            previous[name] = process_sample(data['State']['Pid'], previous.get(name), sample)
            node['stale'] = False
            if (env.get('DATABASE_HOST'), env.get('DATABASE_DBNAME'), env.get('REDIS_HOST'), env.get('REDIS_PORT')) == (
                    'subms-postgres', 'sub2api', 'subms-redis', '6380'):
                if not dependencies_by_slot:
                    dependencies_by_slot = dependencies(env.get('REDIS_PASSWORD', ''))
                sample.update(dependencies_by_slot)
            sample['traffic'] = traffic(name)
        except (AttributeError, KeyError, IndexError, TypeError, ValueError, OSError, subprocess.SubprocessError):
            sample['error'] = 'sampling_incomplete'
    history.append({'at': time.time(), 'nodes': {r['id']: {'http_ms': r['telemetry']['http_ms']}
                                                 for r in rows if not r['stale'] and r['telemetry']['health']}})
    return {'site_id': 'Sub2API · 只读监控', 'configured': True, 'routing_enabled': False, 'nodes': rows,
            'tasks': [], 'history': list(history), 'sample_interval_seconds': INTERVAL}


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def reply(self, status, value):
        result = {'code': 0, 'data': value} if status < 400 else {'code': status, 'message': value}
        raw = json.dumps(result, separators=(',', ':')).encode()
        self.send_response(status)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Cache-Control', 'no-store')
        self.send_header('Content-Length', str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        if self.path == '/releases':
            return self.reply(200, [])
        if self.path != '/state':
            return self.reply(404, 'not_found')
        state = self.server.state
        if not state:
            return self.reply(503, 'waiting_for_sample')
        for node in state['nodes']:
            if time.time() - node['telemetry']['sampled_at'] > STALE:
                node['stale'] = True
                node['telemetry']['ready'] = False
                node['telemetry']['active_requests'] = None
        self.reply(200, state)

    def do_POST(self):
        size = self.headers.get('Content-Length', '0')
        if self.headers.get('Transfer-Encoding') or not re.fullmatch(r'[0-9]{1,5}', size) or int(size) > 16384:
            return self.reply(400, 'invalid_request')
        payload = self.rfile.read(int(size))
        if self.path != '/refresh':
            return self.reply(403, 'monitor_only')
        if len(payload) != int(size) or payload not in (b'', b'{}'):
            return self.reply(400, 'empty_request_only')
        try:
            self.server.channel.send(b'r')
        except BlockingIOError:
            pass  # A sample is already pending.
        self.reply(202, {'accepted': True})


class LocalServer(socketserver.UnixStreamServer):
    state = None

    def get_request(self):
        conn, _ = super().get_request()
        conn.settimeout(2)
        return conn, ('localhost', 0)

    def handle_error(self, request, client_address):
        # Never log client-controlled bytes.
        pass

    def serve(self, channel):
        self.channel = channel
        channel.setblocking(False)
        while True:
            readable = select.select([self, channel], [], [])[0]
            if channel in readable:
                packet = channel.recv(65536)
                if not packet:
                    return
                self.state = json.loads(packet)
            if self in readable:
                self.handle_request()


def main():
    os.umask(0o077)
    if SOCKET.is_socket():
        SOCKET.unlink()
    server = LocalServer(str(SOCKET), Handler)
    os.chown(SOCKET, 0, 1000)
    os.chmod(SOCKET, 0o660)
    parent, child = socket.socketpair(socket.AF_UNIX, socket.SOCK_SEQPACKET)
    # Fork before any Docker/client data is acquired. The HTTP worker cannot
    # open Docker, write the socket directory or inspect the collector.
    if os.fork() == 0:
        parent.close()
        os.setgroups([])
        os.setgid(65534)
        os.setuid(65534)
        server.serve(child)
        return
    child.close()
    server.server_close()
    parent.settimeout(3)
    previous, history = {}, collections.deque(maxlen=60)
    while True:
        start = time.monotonic()
        raw = json.dumps(snapshot(previous, history), allow_nan=False).encode()
        if len(raw) >= 65536:
            raise RuntimeError('sample too large')
        parent.sendall(raw)
        # Refresh wakes the sampler, but even a busy UI cannot sample more
        # than once per five seconds. Discard all but one queued wake-up.
        if select.select([parent], [], [], max(0, INTERVAL - (time.monotonic() - start)))[0]:
            time.sleep(max(0, 5 - (time.monotonic() - start)))
            for _ in range(256):
                if not select.select([parent], [], [], 0)[0]:
                    break
                if not parent.recv(1):
                    raise RuntimeError('worker exited')


if __name__ == '__main__':
    main()
