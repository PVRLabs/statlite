# Monitor Actix Web with StatLite Metrics v1

For a StatLite-only Actix Web deployment, start with Metrics v1. It exposes
essential HTTP signals and application-owned status with fixed-size counters.
The recipe below uses the `statlite-metrics` target. For Prometheus exporters,
see the [native Actix Web target](../../targets/actix.md).

## Add the helper

The [runnable demo](../../../examples/rust-metrics-demo/) uses Actix Web 4.13.0.
Copy [metrics.rs](../../../examples/rust-metrics-demo/src/metrics.rs),
[actix_metrics.rs](../../../examples/rust-metrics-demo/src/actix_metrics.rs)
and [linux_process.rs](../../../examples/rust-metrics-demo/src/linux_process.rs)
into your application. Register `metrics` and the framework module. The helper
uses the framework, the Rust standard library, `serde_json` for JSON, and `time` with its
`formatting` feature for RFC 3339. Reuse these dependencies if your app already
has them.

Create the metrics state **outside** the server factory. Every worker
must share the same counters and startup timestamp. Keep your existing routes,
scopes, and default service on the same `App`.

```rust
let metrics = actix_web::web::Data::new(metrics::Metrics::new());
let server = actix_web::HttpServer::new(move || {
    actix_web::App::new()
        .app_data(metrics.clone())
        .wrap(actix_web::middleware::from_fn(actix_metrics::record))
        .service(actix_metrics::endpoint(app_status))
        // Keep the application's routes and default service here.
});
```

Register the metrics wrapper after middleware whose responses you want counted.
Actix executes the last registered wrapper first.

Pass an application function `fn app_status() -> &'static str` returning your
existing cheap or cached status. The [demo](../../../examples/rust-metrics-demo/src/bin/actix.rs)
returns `UP` as its only status. The scrape returns HTTP 200 with the status in
the JSON body, including when the application reports a degraded state.

The helper reserves `GET /statlite/metrics` and excludes scrapes, including
queries on that URL, from request and duration totals. Counts and elapsed
duration are updated together under one mutex. The scrape copies the totals
under that lock and encodes the JSON after releasing it. Request timing runs
from middleware entry through response creation. Streamed body transfer and
uncaught panics that never produce a response are outside this measurement.

Keep the endpoint on loopback or a private network and disable proxy caching for
it. For multiple processes or replicas, poll a stable endpoint per process with
separate StatLite targets. Each process generates its own `started_at` at
startup.

## Configure and verify

From the public repository root, run the demo with Rust 1.93.0:

```sh
cd examples/rust-metrics-demo
cargo run --locked --release --no-default-features --features actix-demo --bin actix
```

In another terminal, send traffic and inspect the target:

```sh
curl -i http://127.0.0.1:3300/ok
curl -i http://127.0.0.1:3300/unmatched
curl -i http://127.0.0.1:3300/error
curl -fsS http://127.0.0.1:3300/statlite/metrics
statlite inspect http://127.0.0.1:3300/statlite/metrics
```

The JSON should report three requests, one exact 404, one 4xx, one 5xx, and a
positive cumulative duration in seconds. A second scrape should leave the
counters unchanged. Inspection should suggest `type: statlite-metrics`.

Add this target to `statlite.yaml`, run `statlite --config statlite.yaml`, and
send traffic after the first poll establishes a baseline.

```yaml
targets:
  - name: Actix Web
    type: statlite-metrics
    url: http://127.0.0.1:3300/statlite/metrics
```

## Read the dashboard

![StatLite dashboard showing Actix Web request counts, HTTP errors, average latency, process CPU, and RSS](../../images/actix-dashboard.webp)

The example sends successful, slow, unmatched, HTTP 400, and HTTP 500
requests, along with CPU-heavy requests. The dashboard shows counts per
interval. The 4xx series includes exact 404s. Average latency in milliseconds comes from the change in total
duration divided by the change in request count. Attention evaluates the 5xx
rate on the same scrape-excluded traffic.

Collection status shows whether StatLite could poll the endpoint. Application
status comes from the function supplied to the helper. A changed `started_at`
opens a fresh counter baseline and can surface a restart event.

On Linux with readable procfs, the Process runtime chart shows CPU usage in
logical cores and process resident set size (RSS). One core means the process
used one logical CPU's worth of time over the sample interval. The helper
calculates CPU from user plus system ticks divided by the measured wall time
between scrapes. The first scrape establishes a CPU baseline. Memory is the
current Linux `VmRSS` estimate in bytes through `runtime_heap_used_bytes`. The
dashboard displays it on the memory axis. RSS includes resident process
pages and can include shared pages.

The helper reads process statistics only during scrapes and obtains the CPU
tick frequency once at startup. It omits each unavailable field independently.
On other platforms both process metrics are omitted. The recipe omits database
status and host signals.

## Instrumentation overhead

The Linux Metrics v1 recipe measured 45% fewer binary bytes, 23% lower
idle RSS, and an 80% smaller scrape payload than the tested HTTP-only
Prometheus build. The v1 producer maintains five cumulative HTTP totals
regardless of route count. actix-web-prom 0.10.0 records route/status
series and a latency histogram. Its process instrumentation is disabled here.

Bar lengths are relative to the largest value in each column. Footprint is
reported for the request workload without periodic scrapes.

```text
                           Binary size    Idle RSS       Payload size
Uninstrumented             ██████         █████████      n/a
Prometheus HTTP only       ████████████   ████████████   ████████████
Metrics v1 HTTP only       ███████        █████████      ██
Metrics v1 + process       ███████        █████████      ██
```

| Release build | Capabilities | Binary bytes | Idle RSS (KiB) | Between-batch RSS (KiB) | Payload bytes |
| --- | --- | ---: | ---: | ---: | ---: |
| Uninstrumented | Application routes | 2,784,864 | 3,640 | 3,712 | n/a |
| Prometheus HTTP only | HTTP counters and histograms | 5,492,528 | 4,908 | 5,000 | 1,722 |
| Metrics v1 HTTP only | HTTP counts and duration, status, start time | 3,005,808 | 3,652 | 3,748 | 269 |
| Metrics v1 + process | HTTP-only v1 signals plus Linux CPU and RSS | 3,034,032 | 3,756 | 3,860 | 342 |

| Release build | App CPU without scrapes (s) | Workload wall time without scrapes (s) | App CPU with scrapes (s) | Workload wall time with scrapes (s) | Between-batch RSS with scrapes (KiB) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Uninstrumented | 0.15 | 0.799 | n/a | n/a | n/a |
| Prometheus HTTP only | 0.19 | 0.899 | 0.14 | 0.796 | 5,020 |
| Metrics v1 HTTP only | 0.16 | 0.828 | 0.16 | 0.820 | 3,828 |
| Metrics v1 + process | 0.17 | 0.855 | 0.17 | 0.823 | 3,840 |

Medians of three default, unstripped Rust 1.93.0 release runs per
configuration on x86-64 Linux with one vCPU and 512 MiB configured RAM.
Each run warmed up with 100 requests, idled one second, then sent 2,000
successful loopback requests in ten batches with four client threads. The
scrape trial repeated that workload with a scrape roughly every 100 ms.
Between-batch RSS is the median of each run’s largest post-batch sample.
Payload bytes are from the final scrape, with one warmed HTTP route/status
tuple in Prometheus. App CPU counts user and system time. Workload wall time
includes the loopback client and scheduling. Short-run variability limits
what these timings establish about CPU or request latency.

See the [Metrics v1 specification](../../statlite-metrics-v1.md) for the wire
contract and [integration support matrix](../../integrations.md) for target
availability.
