import io
import json
import sys
import unittest
from wsgiref.handlers import SimpleHandler
from wsgiref.util import setup_testing_defaults

from bottle import Bottle

from app import application
from statlite_metrics import METRICS_PATH, StatLiteMetrics


def request(app, path, method="GET"):
    environ = {"PATH_INFO": path, "REQUEST_METHOD": method, "wsgi.input": io.BytesIO()}
    setup_testing_defaults(environ)
    statuses = []

    def start_response(status, headers, exc_info=None):
        statuses.append(int(status.split()[0]))

    response = app(environ, start_response)
    try:
        body = b"".join(response)
    finally:
        if hasattr(response, "close"):
            response.close()
    return statuses[0], body


class BottleMetricsTest(unittest.TestCase):
    def test_contract_and_poll_exclusion(self):
        before = json.loads(request(application, METRICS_PATH)[1])
        for path, expected in (("/", 200), ("/missing", 404), ("/bad-request", 400), ("/error", 503)):
            with self.subTest(path=path):
                self.assertEqual(request(application, path)[0], expected)
        self.assertEqual(request(application, METRICS_PATH, "HEAD")[0], 200)
        status, body = request(application, METRICS_PATH)
        after = json.loads(body)
        self.assertEqual(status, 200)
        self.assertEqual(after["schema"], "statlite-metrics/v1")
        self.assertEqual(after["integration"], "bottle")
        self.assertEqual(after["status"], "UP")
        self.assertEqual(after["started_at"], before["started_at"])
        for key, delta in {
            "requests_total": 4,
            "responses_404_total": 1,
            "responses_4xx_total": 2,
            "responses_5xx_total": 1,
        }.items():
            self.assertEqual(after["metrics"][key] - before["metrics"][key], delta)
        for key in ("request_duration_seconds_total", "uptime_seconds"):
            self.assertGreater(after["metrics"][key], before["metrics"][key])
        self.assertGreaterEqual(after["metrics"]["process_cpu_usage"], 0)
        self.assertGreater(after["metrics"]["runtime_heap_used_bytes"], 0)

    def test_closes_bottle_stream_on_early_disconnect(self):
        app = Bottle()
        metrics = StatLiteMetrics()
        closed = []

        @app.get("/stream")
        def stream():
            try:
                yield b"first"
                yield b"second"
            finally:
                closed.append(True)

        environ = {"PATH_INFO": "/stream"}
        setup_testing_defaults(environ)
        response = metrics.wrap(app)(environ, lambda *args: None)
        self.assertEqual(next(iter(response)), b"first")
        self.assertEqual(metrics.snapshot()["metrics"]["requests_total"], 0)
        response.close()
        response.close()
        self.assertEqual(closed, [True])
        self.assertEqual(metrics.snapshot()["metrics"]["requests_total"], 1)

    def test_rejected_status_replacement_retains_status_already_sent(self):
        metrics = StatLiteMetrics()
        output = io.BytesIO()
        errors = io.StringIO()
        environ = {}
        setup_testing_defaults(environ)
        handler = SimpleHandler(io.BytesIO(), output, errors, environ)

        def app(environ, start_response):
            start_response("404 Not Found", [("Content-Type", "text/plain")])
            yield b"Missing"
            try:
                raise RuntimeError("stream failed")
            except RuntimeError:
                exc_info = sys.exc_info()
                with self.assertRaisesRegex(RuntimeError, "stream failed"):
                    start_response("500 Internal Server Error", [], exc_info)

        handler.run(metrics.wrap(app))

        self.assertEqual(errors.getvalue(), "")
        self.assertIn(b"404 Not Found\r\n", output.getvalue())
        recorded = metrics.snapshot()["metrics"]
        self.assertEqual(recorded["requests_total"], 1)
        self.assertEqual(recorded["responses_404_total"], 1)
        self.assertEqual(recorded["responses_4xx_total"], 1)
        self.assertEqual(recorded["responses_5xx_total"], 0)

    def test_closes_before_iteration(self):
        metrics = StatLiteMetrics()
        closed = []

        class Response:
            def close(self):
                closed.append(True)

        def app(environ, start_response):
            start_response("204 No Content", [])
            return Response()

        response = metrics.wrap(app)({}, lambda *args: None)
        response.close()
        self.assertEqual(closed, [True])
        self.assertEqual(metrics.snapshot()["metrics"]["requests_total"], 1)
