"""Exercise the pinned Rust exporters through the StatLite binary."""

from contextlib import ExitStack
import json
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
import time
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen

APP = "http://127.0.0.1:18094"
STATLITE = "http://127.0.0.1:19094"


def get(url, method="GET"):
    try:
        with urlopen(Request(url, method=method), timeout=2) as response:
            return response.status, response.read()
    except HTTPError as error:
        with error:
            return error.code, error.read()


def wait(process, probe):
    deadline = time.monotonic() + 12
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"process exited: {process.args} ({process.returncode})")
        try:
            if result := probe():
                return result
        except URLError:
            pass
        time.sleep(0.05)
    raise RuntimeError(f"probe timed out while running {process.args}")


def launch(stack, args, **kwargs):
    process = stack.enter_context(subprocess.Popen(args, **kwargs))
    stack.callback(process.terminate)
    return process


def api(route):
    status, body = get(f"{STATLITE}/api/{route}?target=app&range=1h")
    if route == "latest" and status == 404:
        return {}
    assert status == 200, (status, body)
    return json.loads(body)


def wait_for_poll(process, request_total, after=0):
    def baseline():
        latest = api("latest")
        if latest.get("status") != "ok" or latest["poll_id"] <= after:
            return None
        samples = {sample["key"]: sample["value"] for sample in latest["result"]["samples"]}
        if samples.get("http_requests_total") == request_total:
            return latest["poll_id"]
        return None
    return wait(process, baseline)


def smoke(binary, fixture, target_type="axum"):
    with ExitStack() as stack:
        directory = Path(stack.enter_context(TemporaryDirectory(prefix=f"statlite-{target_type}-")))
        app = launch(stack, [fixture])
        metrics = APP + "/metrics"
        assert wait(app, lambda: get(metrics))[0] == 200
        inspect = [binary, "inspect", "--type", target_type, metrics]
        cold = subprocess.check_output(inspect, text=True)
        assert "Compatibility: partial" in cold, cold
        status, warm_body = get(APP + "/item/1")
        assert status == 200
        workers = {warm_body}
        inspected = subprocess.check_output(inspect, text=True)
        assert "Compatibility: compatible" in inspected and "✓ latency" in inspected, inspected
        other_type = "actix" if target_type == "axum" else "axum"
        wrong = subprocess.run(
            [binary, "inspect", "--type", other_type, metrics], capture_output=True, text=True
        )
        assert wrong.returncode != 0, wrong.stdout
        settings = {
            "server": {"listen": "127.0.0.1:19094"},
            "storage": {"sqlite_path": str(directory / "statlite.sqlite")},
            "polling": {"interval": "1s", "timeout": "1s"},
            "targets": [{"name": "app", "type": target_type, "url": metrics}],
        }
        config = directory / "statlite.json"
        config.write_text(json.dumps(settings))
        process = launch(stack, [binary, "--config", str(config)])
        baseline = wait_for_poll(process, 1)
        assert b'status="500"' not in get(metrics)[1]
        assert get(APP + "/item/0")[0] == 500
        first_error = wait_for_poll(process, 2, baseline)
        first = next(p for p in api("series")["points"] if p["poll_id"] == first_error)
        assert first.get("requests") is None and first.get("http_5xx") is None, first

        assert get(APP + "/unknown/1")[0] == 404
        seeded = wait_for_poll(process, 3, first_error)
        for i in range(2, 9):
            status, body = get(f"{APP}/item/{i}")
            assert status == 200
            workers.add(body)
        if target_type == "actix":
            assert workers == {b"0", b"1"}, workers
        assert get(APP + "/unknown/2")[0] == 404
        for _ in range(2):
            assert get(APP + "/item/0")[0] == 500
        after = wait_for_poll(process, 13, seeded)
        points = [p for p in api("series")["points"] if seeded < p["poll_id"] <= after]
        assert points and points[-1]["poll_id"] == after, points
        for key, expected in (("requests", 10), ("http_404", 1), ("http_4xx", 1), ("http_5xx", 2)):
            assert sum(point[key] for point in points) == expected, (key, points)
        assert all(p.get("average_latency_seconds") is not None for p in points if p["requests"]), points

        status, body = get(metrics)
        assert status == 200
        assert b'endpoint="/item/{id}"' in body and b'endpoint="__unmatched__"' in body, body
        assert b'endpoint="/metrics"' not in body and b'endpoint="/unknown/' not in body, body
        scrape_only = wait_for_poll(process, 13, after)
        last = next(p for p in api("series")["points"] if p["poll_id"] == scrape_only)
        assert last["requests"] == 0 and last["http_5xx"] == 0, last
    print(f"{target_type} smoke test passed")


if __name__ == "__main__":
    binary, fixture = (str(Path(arg).resolve()) for arg in sys.argv[1:3])
    smoke(binary, fixture, *sys.argv[3:])
