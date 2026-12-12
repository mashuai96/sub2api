import http.client
import json
import os
import socket
import tempfile
import threading
import time
import unittest

import compose_observer as observer


class ObserverTest(unittest.TestCase):
    def test_only_numeric_completion_metrics_leave_log_reader(self):
        lines = ['http request completed {"path":"/v1/responses","status_code":200,"private":"opaque"}',
                 'http request completed {"path":"/messages","status_code":429}',
                 'http request completed {"path":"/admin","status_code":400}',
                 'http request completed {not JSON}', 'unrelated']
        metrics = observer.completions(lines, True)
        self.assertEqual((2, 1, True), (metrics['requests'], metrics['errors'], metrics['truncated']))
        self.assertNotIn('opaque', json.dumps(metrics))

    def test_unix_api_refresh_stale_and_denials(self):
        with tempfile.TemporaryDirectory() as directory:
            path = os.path.join(directory, 'observer.sock')
            with observer.LocalServer(path, observer.Handler) as server:
                source, sink = socket.socketpair(socket.AF_UNIX, socket.SOCK_SEQPACKET)
                thread = threading.Thread(target=server.serve, args=(sink,), daemon=True)
                thread.start()

                def request(method, endpoint, data=None):
                    client = http.client.HTTPConnection('localhost', timeout=2)
                    client.sock = socket.socket(socket.AF_UNIX)
                    client.sock.settimeout(2)
                    client.sock.connect(path)
                    try:
                        client.request(method, endpoint, data)
                        res = client.getresponse()
                        return res.status, json.loads(res.read())
                    finally:
                        client.close()
                try:
                    self.assertEqual(503, request('GET', '/state')[0])
                    source.send(json.dumps({'nodes': [{'stale': False, 'telemetry': {
                        'sampled_at': time.time() - 120, 'active_requests': 42, 'ready': True}}]}).encode())
                    state = request('GET', '/state')[1]['data']['nodes'][0]
                    self.assertTrue(state['stale'])
                    self.assertFalse(state['telemetry']['ready'])
                    self.assertIsNone(state['telemetry']['active_requests'])
                    for endpoint in ['/tasks', '/tasks/a/cancel', '/tasks/a/reconcile']:
                        self.assertEqual(403, request('POST', endpoint, '{}')[0])
                    self.assertEqual(400, request('POST', '/refresh', '{"host":"invalid"}')[0])
                    self.assertEqual(202, request('POST', '/refresh', '{}')[0])
                    source.settimeout(2)
                    self.assertEqual(b'r', source.recv(8))
                    self.assertEqual([], request('GET', '/releases')[1]['data'])
                finally:
                    source.close()
                    thread.join(3)
                    sink.close()
                    self.assertFalse(thread.is_alive())


if __name__ == '__main__':
    unittest.main()
