#!/usr/bin/env python3
"""Test ntfy against a disposable loopback HTTPS server on Linux."""
from http.server import BaseHTTPRequestHandler, HTTPServer
import os
from pathlib import Path
import shutil
import ssl
import subprocess
import tempfile
import threading
import unittest

HELPER = Path(__file__).with_name("notify-ntfy.sh")


class Notifications(unittest.TestCase):
    def test_delivery(self):
        requests = []
        status = 200

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self):
                body = self.rfile.read(int(self.headers["Content-Length"]))
                requests.append((self.path, self.headers.get("Authorization"), body))
                self.send_response(status)
                self.send_header("Content-Length", str(len(b"private response")))
                self.end_headers()
                self.wfile.write(b"private response")

            def log_message(self, *args):
                pass

        with tempfile.TemporaryDirectory() as directory, HTTPServer(("127.0.0.1", 0), Handler) as server:
            root = Path(directory)
            cert, key = root / "cert.pem", root / "key.pem"
            subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
                            "-subj", "/CN=localhost", "-addext", "subjectAltName=IP:127.0.0.1",
                            "-keyout", key, "-out", cert], check=True, capture_output=True)
            context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            context.load_cert_chain(cert, key)
            server.socket = context.wrap_socket(server.socket, server_side=True)
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            state = root / "state"
            url = f"https://127.0.0.1:{server.server_port}/private-topic"

            no_jq = root / "bin"
            no_jq.mkdir()
            for name in ("sh", "dirname", "curl", "flock", "mktemp", "mv", "cat", "rm"):
                (no_jq / name).symlink_to(shutil.which(name))

            def run(code, expected=0, token="", endpoint=url, mode="summary", line="private",
                    path=os.environ["PATH"]):
                env = dict(os.environ, STATE_FILE=str(state), CHECK_NAME="Shop HTTP 5xx",
                           NTFY_URL=endpoint, NTFY_TOKEN=token, CURL_CA_BUNDLE=str(cert),
                           no_proxy="127.0.0.1", ALERT_DETAIL=mode, LINE=line, PATH=path)
                result = subprocess.run([HELPER, "sh", "-c",
                                         f'echo "$LINE"; echo private; echo private >&2; exit {code}'],
                                        env=env, capture_output=True, text=True)
                self.assertEqual(result.returncode, expected, result.stderr)
                self.assertNotIn("private", result.stdout + result.stderr)

            try:
                run(0)
                run(1, 2, "private\nheader")
                run(1, 2, endpoint=url + '"\n')
                run(1, 2, "private", url.replace("https:", "http:"))
                self.assertEqual(requests, [])
                run(1, path=str(no_jq))
                run(1)
                run(2, 2)
                self.assertEqual(requests, [("/private-topic", None, b"ALERT: Shop HTTP 5xx")])
                for status in (302, 401, 500):
                    run(0, 2, "private")
                    self.assertEqual(state.read_text(), "unhealthy\n")
                status = 200
                run(0, token="private")
                self.assertEqual(requests[-1], ("/private-topic", "Bearer private",
                                                b"RECOVERY: Shop HTTP 5xx"))
                self.assertEqual(state.read_text(), "healthy\n")
                run(1, mode="full", line="ALERT: High error rate")
                self.assertEqual(requests[-1][2], b"ALERT: Shop HTTP 5xx\nHigh error rate")
                run(0, mode="full", line="OK: password=private")
                self.assertEqual(requests[-1][2], b"RECOVERY: Shop HTTP 5xx")
            finally:
                server.shutdown()
                thread.join()
            server.server_close()
            run(1, 2)
            self.assertEqual(state.read_text(), "healthy\n")


if __name__ == "__main__":
    unittest.main()
