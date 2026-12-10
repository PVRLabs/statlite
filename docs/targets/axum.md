# Axum metrics

Use this target with one Axum 0.8.9 process exposing the default HTTP families
from axum-prometheus 0.10.1. Install one recorder for the process and expose
its render handle on a dedicated metrics route. Configure the middleware
with the actual metrics path and a constant fallback for unmatched paths.
[axum-prometheus builder API](https://docs.rs/axum-prometheus/0.10.1/axum_prometheus/type.PrometheusMetricLayerBuilder.html)

```rust
use axum::{Router, routing::get};
use axum_prometheus::{EndpointLabel, PrometheusMetricLayerBuilder};

fn with_metrics(app: Router) -> Router {
    let (layer, handle) = PrometheusMetricLayerBuilder::new()
        .with_ignore_pattern("/metrics")
        .with_endpoint_label_type(EndpointLabel::MatchedPathWithFallbackFn(
            |_| "__unmatched__".into(),
        ))
        .with_default_metrics()
        .build_pair();

    app.route("/metrics", get(move || std::future::ready(handle.render())))
        .layer(layer)
}
```

Send requests to an application route and an unmatched URL. Check that the
exporter uses labels such as `endpoint="/items/{id}"` and
`endpoint="__unmatched__"`. Repeated scrapes should leave response counts
unchanged. When a proxy rewrites the scrape URL, use the application-side
path in `with_ignore_pattern`. Choose an external scrape path distinct from
every application endpoint label. StatLite rejects a tuple whose endpoint
label matches the path in the configured scrape URL. For example, if the
proxy rewrites `/metrics` to `/internal/metrics`, the Axum app must reserve
`/metrics` as well. Traffic to an application route labeled `/metrics` would
cause polling to fail even with `/internal/metrics` correctly excluded.

```sh
statlite inspect --type axum http://localhost:3000/metrics
```

Add this entry to `targets` in your [StatLite configuration](../configuration.md).

```yaml
targets:
  - name: axum-app
    type: axum
    url: http://localhost:3000/metrics
```

StatLite reads completed responses from `axum_http_requests_total` by
`endpoint`, `method`, and exact numeric `status`. It maps these to requests,
404, 4xx (including 404), and 5xx counters. Average latency uses interval
deltas from the request counters and the paired cumulative duration in seconds.
When histogram populations disagree, usable request and error counts continue
and latency is omitted for the affected interval. A panic that disconnects the
client without an HTTP response contributes no status count.

StatLite accepts up to 256 selected request tuples per scrape. A single scrape
cannot distinguish a literal route from a raw request path, so cardinality
depends on the middleware configuration. If the scrape fails after a routing
or exporter change, verify the family names, scrape exclusion, route templates,
and unmatched fallback before resuming traffic.

For HTTP-only collection, the first successful poll establishes a baseline.
A failed or empty scrape,
a lost or decreasing tuple, or a newly observed positive tuple resets the
baseline. In particular, the first 500 on a previously successful route can
be omitted from Attention. Detection can be delayed until a later error is
counted in a valid interval, and an isolated first 500 may never contribute
to Attention. A restart whose
counters catch up between polls can escape detection because the HTTP profile
has no process identity.

## Optional Linux process metrics

On Linux, add `metrics-process = "=2.4.3"`. After installing the Prometheus
recorder, create one collector, describe its metrics, and collect before
rendering each scrape. Replace the scrape handler in the example with:

```rust
let collector = std::sync::Arc::new(metrics_process::Collector::default());
collector.describe();
app.route("/metrics", get(move || {
    collector.collect();
    std::future::ready(handle.render())
}))
.layer(layer)
```
Expose the unlabeled `process_start_time_seconds` and
`process_cpu_seconds_total` families alongside the HTTP families. StatLite
uses a valid start time for uptime and restart detection. CPU appears in
cores after two valid observations from the same process. Whole-second
CPU counter resolution can produce coarse values over short intervals.
With verified same-process continuity, the first newly observed 500 can
count in the interval. HTTP-only collection remains available without these
families.

For StatLite-only deployments, see the [Axum Metrics v1 recipe](../integrate/rust/axum.md).
