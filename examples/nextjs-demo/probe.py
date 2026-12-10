"""Verify completed HTTP response metrics on a production Next.js build."""
import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
from datetime import datetime, timezone
from http.client import HTTPConnection
import json
import os
from pathlib import Path
import platform
import re
import subprocess
import tempfile
import time

HOST = "127.0.0.1"
PORT = 19115
CASE = "/api/case/"
METRICS = "/statlite/metrics"
KEYS = (
    "requests_total", "responses_404_total", "responses_4xx_total",
    "responses_5xx_total", "request_duration_seconds_total",
)


def request(path, method="GET", form=None):
    conn = HTTPConnection(HOST, PORT, timeout=10)
    start = time.perf_counter()
    try:
        headers = {}
        payload = None
        if form:
            boundary = "statlite-fixture"
            headers["Origin"] = f"http://{HOST}:{PORT}"
            headers["Content-Type"] = f"multipart/form-data; boundary={boundary}"
            payload = "".join(
                f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"\r\n\r\n{value}\r\n'
                for name, value in form.items()
            ) + f"--{boundary}--\r\n"
        conn.request(method, path, payload, headers)
        response = conn.getresponse()
        headers_at = time.perf_counter()
        body = response.read()
        return {
            "method": method, "path": path, "status": response.status,
            "headers_seconds": headers_at - start, "seconds": time.perf_counter() - start,
            "cache": response.getheader("x-nextjs-cache"),
            "location": response.getheader("location"),
        }, body
    finally:
        conn.close()


@contextmanager
def server(mode, enabled):
    command = ["node", "node_modules/next/dist/bin/next", "start", "-H", HOST, "-p", str(PORT)]
    if mode == "standalone":
        command = ["node", ".next/standalone/server.js"]
    env = dict(os.environ, METRICS=str(int(enabled)), NEXT_TELEMETRY_DISABLED="1",
               HOSTNAME=HOST, PORT=str(PORT))
    with tempfile.TemporaryFile(mode="w+") as log:
        process = subprocess.Popen(command, env=env, stdout=log, stderr=log)
        try:
            for _ in range(100):
                try:
                    if request(METRICS)[0]["status"] == (200 if enabled else 404):
                        break
                except OSError:
                    pass
                if process.poll() is not None:
                    break
                time.sleep(.1)
            else:
                raise RuntimeError("fixture readiness timed out")
            if process.poll() is not None:
                log.seek(0)
                raise RuntimeError(log.read())
            yield process
        except Exception:
            log.seek(0)
            print(log.read())
            raise
        finally:
            process.terminate()
            process.wait(timeout=10)


class Verification:
    def __init__(self):
        self.results = {}
        self.captures = []

    def scrape(self, name=None, path=METRICS):
        response, body = request(path)
        assert response["status"] == 200, response
        if name:
            self.captures.append({"name": name, "body": body.decode()})
        data = json.loads(body)
        assert data["schema"] == "statlite-metrics/v1"
        return data, len(body)

    def batch(self, name, traffic, minimum=0):
        before, _ = self.scrape(f"{name}-before")
        responses = traffic()
        after, size = self.scrape(f"{name}-after")
        statuses = [row["status"] for row in responses]
        old, new = before["metrics"], after["metrics"]
        delta = {key: new[key] - old[key] for key in KEYS}
        self.results[name] = {"traffic": responses, "delta": delta, "payload_bytes": size}
        expected = (len(statuses), statuses.count(404),
                    sum(400 <= code < 500 for code in statuses),
                    sum(500 <= code < 600 for code in statuses))
        assert tuple(delta[key] for key in KEYS[:4]) == expected, (name, expected, delta)
        duration = delta[KEYS[4]]
        assert before["started_at"] == after["started_at"]
        assert old.keys() - {"process_cpu_usage"} == new.keys() - {"process_cpu_usage"}
        if responses:
            assert minimum <= duration <= sum(row["seconds"] for row in responses) + .05
            assert duration > 0
            self.results[name]["average_seconds"] = duration / len(responses)
        else:
            assert duration == 0
        return after

    def single(self, name, path, status, minimum=0, method="GET"):
        self.batch(name, lambda: [checked(path, status, method)], minimum)


def checked(path, status, method="GET", form=None):
    row, _ = request(path, method, form)
    assert row["status"] == status, row
    return row


def verify(mode, output):
    verifier = Verification()
    output.mkdir(parents=True, exist_ok=True)
    with server(mode, True):
        for name, path, status in [
            ("static-page", "/", 200), ("cached-page", "/", 200),
            ("public-asset", "/asset.txt", 200), ("ssr", "/ssr", 200),
            ("api", CASE + "ok", 200), ("explicit-404", CASE + "missing", 404),
            ("unmatched", "/no-such-page", 404), ("explicit-400", CASE + "bad", 400),
            ("explicit-503", CASE + "failed", 503), ("unhandled-route", CASE + "throw", 500),
            ("unhandled-ssr", "/ssr?fail=1", 500), ("redirect", "/moved", 308),
        ]:
            verifier.single(name, path, status)

        html = request("/")[1].decode()
        chunk = re.search(r'<script src="(/_next/static/[^"]+)"', html)[1]
        verifier.single("next-static-chunk", chunk, 200)
        verifier.single("framework-405", CASE + "ok", 405, method="POST")
        verifier.single("slow", CASE + "slow", 200, .16)
        verifier.single("stream", CASE + "stream", 200, .16)
        html = request("/action")[1].decode()
        action = re.search(r'name="(\$ACTION_ID_[^"]+)"', html)[1]
        verifier.batch("action", lambda: [checked("/action", 303, "POST", {action: ""})])

        def scrapes():
            for i in range(4):
                verifier.scrape(path=f"{METRICS}?poll={i}")
            return []

        verifier.batch("scrape-exclusion", scrapes)

        def concurrent():
            with ThreadPoolExecutor(max_workers=12) as pool:
                pending = [
                    pool.submit(checked, CASE + f"id-{i}?q={i}", 200)
                    for i in range(20)
                ] + [
                    pool.submit(checked, f"/unmatched-{i}", 404) for i in range(20)
                ]
                for _ in range(4):
                    pending.append(pool.submit(checked, CASE + "slow", 200))
                scrapes_pending = [pool.submit(scrapes) for _ in range(4)]
                for job in scrapes_pending:
                    job.result()
                return [job.result() for job in pending]

        verifier.batch("concurrent", concurrent, .64)

        def attention():
            return ([checked(CASE + "ok", 200) for _ in range(8)]
                    + [checked(CASE + "failed", 503), checked(CASE + "throw", 500)])

        before = verifier.batch("attention", attention)
        # Fast hosts may finish the traffic before the first CPU sample window.
        if "process_cpu_usage" not in before["metrics"]:
            time.sleep(1)
        runtime, _ = verifier.scrape("runtime")
        assert runtime["metrics"]["process_cpu_usage"] >= 0
        assert runtime["metrics"]["runtime_heap_used_bytes"] > 0
        assert all(runtime["metrics"][key] == before["metrics"][key] for key in KEYS)
    with server(mode, True):
        cold, _ = verifier.scrape("restart-cold")
        assert cold["started_at"] != before["started_at"]
        assert all(cold["metrics"][key] == 0 for key in KEYS)
        verifier.single("restart-recovery", CASE + "ok", 200)
    (output / "scrapes.jsonl").write_text("".join(json.dumps(row) + "\n" for row in verifier.captures))
    return verifier.results


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("start", "standalone"))
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    report = {
        "utc": datetime.now(timezone.utc).isoformat(),
        "platform": platform.platform(), "node": subprocess.check_output(["node", "-v"], text=True).strip(),
        "python": platform.python_version(), "mode": args.mode,
    }
    report["results"] = verify(args.mode, args.output)
    (args.output / "results.json").write_text(json.dumps(report, indent=2) + "\n")
    print(f"Verified {args.mode}: {args.output / 'results.json'}")
