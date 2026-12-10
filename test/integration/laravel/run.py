"""Exercise the stock Saimaz exporter through the StatLite binary."""

from contextlib import ExitStack
import json
import os
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
import time
from urllib.error import HTTPError, URLError
from urllib.request import urlopen

FIXTURE = Path(__file__).resolve().parent
APP = "http://127.0.0.1:18093"
STATLITE = "http://127.0.0.1:19093"


def get(url):
    try:
        with urlopen(url, timeout=2) as response:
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


def smoke(binary):
    (FIXTURE / "bootstrap/cache").mkdir(parents=True, exist_ok=True)
    (FIXTURE / "storage/logs").mkdir(parents=True, exist_ok=True)
    with ExitStack() as stack:
        directory = Path(stack.enter_context(TemporaryDirectory(prefix="statlite-laravel-")))
        php = launch(
            stack,
            ["php", "-d", "apc.enable_cli=1", "-S", "127.0.0.1:18093", "router.php"],
            cwd=FIXTURE,
            env=dict(os.environ, PROMETHEUS_ENABLED="true", PROMETHEUS_STORAGE="apc",
                     PROMETHEUS_NAMESPACE="smoke", PROMETHEUS_ALLOWED_IPS="127.0.0.1",
                     APP_DEBUG="true", LOG_CHANNEL="stderr"),
        )
        metrics = APP + "/metrics"
        cold_status, cold_body = wait(php, lambda: get(metrics))
        assert cold_status == 200 and not cold_body.strip(), (cold_status, cold_body)
        assert get(APP + "/item/200")[0] == 200
        inspected = subprocess.check_output(
            [binary, "inspect", "--type", "laravel", "--prometheus-namespace", "smoke", metrics],
            text=True,
        )
        assert "Compatibility: compatible" in inspected and "✓ latency" in inspected, inspected
        settings = {
            "server": {"listen": "127.0.0.1:19093"},
            "storage": {"sqlite_path": str(directory / "statlite.sqlite")},
            "polling": {"interval": "1s", "timeout": "1s"},
            "targets": [{"name": "app", "type": "laravel", "url": metrics,
                         "prometheus_namespace": "smoke"}],
        }
        config = directory / "statlite.json"
        config.write_text(json.dumps(settings))
        process = launch(stack, [binary, "--config", str(config)])
        baseline = wait_for_poll(process, 1)
        assert b'status="500"' not in get(metrics)[1]
        assert get(APP + "/item/500")[0] == 500
        first_error = wait_for_poll(process, 2, baseline)
        assert b'status="500"' in get(metrics)[1]
        points = api("series")["points"]
        first = next(point for point in points if point["poll_id"] == first_error)
        assert first.get("requests") is None and first.get("http_5xx") is None, first

        for status in (400, 404):
            assert get(f"{APP}/item/{status}")[0] == status
        seeded = wait_for_poll(process, 4, first_error)
        for status in (200, 400, 404, 500):
            assert get(f"{APP}/item/{status}")[0] == status
        after = wait_for_poll(process, 8, seeded)
        points = [point for point in api("series")["points"] if seeded < point["poll_id"] <= after]
        assert points and points[-1]["poll_id"] == after, points
        for key, expected in (("requests", 4), ("http_404", 1), ("http_4xx", 2), ("http_5xx", 1)):
            assert sum(point[key] for point in points) == expected, (key, points)
        assert all(point.get("average_latency_seconds") is not None for point in points if point["requests"]), points
        scrape_only = wait_for_poll(process, 8, after)
        last = next(point for point in api("series")["points"] if point["poll_id"] == scrape_only)
        assert last["requests"] == 0 and last["http_5xx"] == 0, last
    print("Laravel Saimaz smoke test passed")


if __name__ == "__main__":
    smoke(str(Path(sys.argv[1]).resolve()))
