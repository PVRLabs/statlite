"""Process-local StatLite Metrics v1 instrumentation for a Bottle WSGI app."""

import threading
import time
import tracemalloc
from datetime import datetime, timezone


METRICS_PATH = "/statlite/metrics"


class MeasuredResponse:
    def __init__(self, response, finish):
        self.response = response
        self.finish = finish

    def __iter__(self):
        return iter(self.response)

    def close(self):
        if self.finish is None:
            return
        finish, self.finish = self.finish, None
        try:
            close = getattr(self.response, "close", None)
            if close is not None:
                close()
        finally:
            finish()


class StatLiteMetrics:
    def __init__(self):
        self._lock = threading.Lock()
        self._started_at = datetime.now(timezone.utc).isoformat()
        self._started = self._cpu_wall = time.monotonic()
        self._cpu_time = time.process_time()
        if not tracemalloc.is_tracing():
            tracemalloc.start()
        self._http = {
            "requests_total": 0,
            "responses_404_total": 0,
            "responses_4xx_total": 0,
            "responses_5xx_total": 0,
            "request_duration_seconds_total": 0.0,
        }

    def wrap(self, app):
        def instrumented(environ, start_response):
            if (environ.get("PATH_INFO") == METRICS_PATH
                    and environ.get("REQUEST_METHOD") in ("GET", "HEAD")):
                return app(environ, start_response)

            started = time.monotonic()
            status_code = 500

            def record_status(status, headers, exc_info=None):
                nonlocal status_code
                write = start_response(status, headers, exc_info)
                # A rejected replacement must preserve the status already sent.
                status_code = int(status.split(" ", 1)[0])
                return write

            def finish():
                self._record(status_code, time.monotonic() - started)

            try:
                response = app(environ, record_status)
            except BaseException:
                finish()
                raise
            return MeasuredResponse(response, finish)

        return instrumented

    def _record(self, status_code, duration):
        with self._lock:
            self._http["requests_total"] += 1
            self._http["request_duration_seconds_total"] += duration
            if status_code == 404:
                self._http["responses_404_total"] += 1
            if 400 <= status_code < 500:
                self._http["responses_4xx_total"] += 1
            if 500 <= status_code < 600:
                self._http["responses_5xx_total"] += 1

    def snapshot(self, status="UP"):
        with self._lock:
            now = time.monotonic()
            cpu_time = time.process_time()
            elapsed = now - self._cpu_wall
            cpu_usage = (cpu_time - self._cpu_time) / elapsed if elapsed > 0 else 0.0
            self._cpu_wall, self._cpu_time = now, cpu_time
            metrics = {
                **self._http,
                "process_cpu_usage": cpu_usage,
                "runtime_heap_used_bytes": tracemalloc.get_traced_memory()[0],
                "uptime_seconds": now - self._started,
            }
        return {
            "schema": "statlite-metrics/v1",
            "integration": "bottle",
            "status": status,
            "started_at": self._started_at,
            "metrics": metrics,
        }
