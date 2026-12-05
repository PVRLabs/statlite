# Flask application monitoring

Use `type: flask` to monitor a Flask application through
`prometheus-flask-exporter`. The verified setup uses Linux, CPython 3.12.3,
Flask 3.1.2, prometheus-flask-exporter 0.23.2, and the Prometheus Python
client 0.23.1.

## Instrument the application

Install `prometheus-flask-exporter` in the application's Python environment.
Initialize the exporter with its default options when creating the Flask app.

```python
from flask import Flask
from prometheus_flask_exporter import PrometheusMetrics

app = Flask(__name__)
metrics = PrometheusMetrics(app)
```

Use one serving process. The exporter serves `/metrics` on the application
listener and excludes its own scrapes from the default HTTP metrics.

## Configure and inspect the target

```yaml
targets:
  - name: orders
    type: flask
    url: http://127.0.0.1:8000/metrics
```

Use the metrics URL reachable from StatLite. For a protected endpoint,
configure polling credentials in the [Basic Auth block](../configuration.md#basic-auth).

```sh
statlite inspect --type flask http://127.0.0.1:8000/metrics
```

Cold inspection reports partial compatibility until an application request
initializes the HTTP counters. Inspection then shows the available HTTP
and process capabilities.

## Read the dashboard

![StatLite dashboard showing Flask requests, HTTP errors, latency, and process CPU](../images/flask-dashboard.webp)

The example shows traffic from one Flask process and a detected restart.

### Single-process dashboard coverage

| Signal | Availability |
| --- | --- |
| Requests, exact 404, 4xx, and 5xx | From completed response statuses |
| Average response time | When the duration histogram matches the completed responses |
| Process CPU and restart detection | With compatible process metrics, verified on Linux |
| Runtime heap | Unavailable |
| Verified coverage | 7 of 8 signals |

Unmatched URLs count toward exact 404 and 4xx. Explicit and unhandled 500s
each count once toward requests and 5xx. CPU is measured in logical cores
between observations of the same process. A restart establishes a fresh
baseline. UP indicates that StatLite collected metrics successfully.
Application health is unavailable.

The default histogram creates a series for each method, concrete URL path,
and status. For example, requests to `/orders/12` and `/orders/13` use
different series even when they share one Flask route. StatLite tracks at
most 256 duration tuples. After the limit is exceeded, valid request and
error counts continue while latency is unavailable. In a single-process
deployment, restarting the process clears the exporter's accumulated series.
In a multiprocess deployment, worker replacement retains the histogram
files and their accumulated series. To clear them, stop the entire deployment
and start it with a fresh metrics directory. Latency resumes once StatLite
collects two compatible observations. See the
[Flask metric reference](../metrics.md#flask-http-and-process-metrics) for
count and continuity details.

This profile uses the exporter's default histogram grouping.

## Two Gunicorn workers with a shared registry

Install Gunicorn alongside Flask and the exporter. Replace
`PrometheusMetrics(app)` with:

```python
from prometheus_flask_exporter.multiprocess import GunicornInternalPrometheusMetrics

metrics = GunicornInternalPrometheusMetrics(app)
```

Add the worker-exit hook to `gunicorn.conf.py`:

```python
from prometheus_flask_exporter.multiprocess import GunicornInternalPrometheusMetrics


def child_exit(server, worker):
    GunicornInternalPrometheusMetrics.mark_process_dead_on_child_exit(worker.pid)
```

Set the shared directory before Python imports the Prometheus client.
Substitute your Flask application module in the Gunicorn command:

```sh
export PROMETHEUS_MULTIPROC_DIR="$(mktemp -d)"
gunicorn --config gunicorn.conf.py --bind 127.0.0.1:8000 \
  --workers 2 --worker-class gthread --threads 2 myapp:app
```

Either worker serves the same cumulative HTTP metrics at `/metrics`. Use
the same StatLite target configuration. The shared registry provides HTTP
counts, Attention, and average latency when duration counts match.
CPU, heap, and process restart identity are unavailable.

Keep the directory and its counter and histogram files across individual
worker replacements. Clean up after the full deployment stops and create
a fresh directory for the next start. Use one directory dedicated to this
deployment on one host. A new positive request tuple or a visible reset
establishes a fresh baseline, so that interval's deltas are unavailable.
A full restart can escape detection if the counters regrow past their
previous values between scrapes. This recipe was verified on Linux with
Gunicorn 23.0.0 and the Flask and exporter versions listed above.
