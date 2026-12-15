# Integrate Bottle with StatLite Metrics

Monitor a single Bottle process with the [Metrics v1 contract](../../statlite-metrics-v1.md)
and the existing `statlite-metrics` target. The [demo](../../../examples/python-bottle-demo/)
was tested with Python 3.14.6 and Bottle 0.13.4. Its helper uses the Python
standard library.

## Add the WSGI middleware

Copy [`statlite_metrics.py`](../../../examples/python-bottle-demo/statlite_metrics.py)
into your application. Register the metrics route on your Bottle app and serve
the wrapped WSGI callable. Initialize the helper once in the serving process.

```python
from bottle import Bottle

from statlite_metrics import METRICS_PATH, StatLiteMetrics

app = Bottle()
metrics = StatLiteMetrics()

@app.get(METRICS_PATH)
def statlite_metrics():
    return metrics.snapshot()

application = metrics.wrap(app)
```

The wrapper observes ordinary requests until the WSGI server closes the
response iterable, including streamed responses. GET and HEAD requests to the
metrics route are excluded. An interrupted stream keeps the HTTP status already
sent. Counters and CPU sampling are process-local. Use one worker and one replica
per target so successive polls read the same counters.

The middleware wraps file responses too. WSGI servers that recognize the
original `wsgi.file_wrapper` may fall back to ordinary streaming and lose
zero-copy file transfers.

The example returns `UP` when the application can serve the snapshot. Pass
`status=...` from a cached readiness check if you want the status to reflect
application dependencies. Keep the metrics route reachable only by trusted
clients, such as through loopback or a private network. StatLite polls the
endpoint without credentials.

## Run and verify the demo

From the repository root, start Bottle.

```sh
cd examples/python-bottle-demo
python3 -m venv .venv
. .venv/bin/activate
python -m pip install -r requirements.txt
python app.py
```

In a second terminal, change into the same directory, inspect the endpoint, and
start StatLite using the [demo YAML](../../../examples/python-bottle-demo/statlite.yaml).

```sh
statlite inspect http://127.0.0.1:8080/statlite/metrics
statlite --config statlite.yaml
```

After the first poll, send a few requests. Expect status codes 200, 404, 400,
and 503, respectively. The snapshot shows the cumulative totals, with the 404
also included in the 4xx count. Repeated snapshots leave the HTTP counters
unchanged.

```sh
for route in / /missing /bad-request /error; do
  curl -s -o /dev/null -w '%{http_code}\n' "http://127.0.0.1:8080$route"
done
curl -s http://127.0.0.1:8080/statlite/metrics
```

## Reading the dashboard

![StatLite dashboard for ProjCTL showing Bottle request counts, HTTP errors, latency, and process CPU and memory](../../images/bottle-dashboard.webp)

Open `http://127.0.0.1:9090` after the next poll. StatLite derives traffic and
errors from counter changes between polls, and average response time from
the matching change in cumulative request duration. CPU is average CPU usage
in logical cores between snapshots. Process memory shows current Python
allocations traced by `tracemalloc`. Allocation tracing adds overhead, so
measure its cost with your workload. The helper records a stable start time
and elapsed uptime for restart detection.

The Bottle recipe leaves host metrics to [StatLite self-monitoring](../../configuration.md#statlite-self-monitoring)
when both services run on the same host. The self target reports CPU, memory,
and filesystem capacity as seen by StatLite. Its disk reading covers the
filesystem containing StatLite's database, so place the database on the
filesystem you intend to monitor.
