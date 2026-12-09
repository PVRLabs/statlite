# Actix Web metrics

Use this target with one Actix Web 4.13.0 process exposing the `actix`
namespace from actix-web-prom 0.10.0. Create the middleware before calling
`HttpServer::new` and clone it into each worker so the workers share one
registry. Exclude the scrape route and use a constant label for unmatched
paths.

```rust
use actix_web::{App, HttpServer, web};
use actix_web_prom::PrometheusMetricsBuilder;

#[actix_web::main]
async fn main() -> std::io::Result<()> {
    let metrics = PrometheusMetricsBuilder::new("actix")
        .endpoint("/metrics")
        .exclude("/metrics")
        .mask_unmatched_patterns("__unmatched__")
        .build()
        .expect("Actix Web metrics");

    HttpServer::new(move || {
        App::new()
            .wrap(metrics.clone())
            .route("/items/{id}", web::get().to(|| async { "ok" }))
    })
    .bind("127.0.0.1:3000")?
    .run()
    .await
}
```

Send requests to a matched route and an unmatched URL. Check that
`actix_http_requests_total` uses labels such as `endpoint="/items/{id}"` and
`endpoint="__unmatched__"`, and that repeated scrapes leave the counters
unchanged. If a proxy rewrites the scrape path, exclude the path seen by
Actix Web and use an external path distinct from every application endpoint
label. StatLite rejects tuples whose endpoint label matches the configured
scrape path.

```sh
statlite inspect --type actix http://localhost:3000/metrics
```

Add this entry to `targets` in your [StatLite configuration](../configuration.md).

```yaml
targets:
  - name: actix-app
    type: actix
    url: http://localhost:3000/metrics
```

StatLite selects the fixed `actix` namespace. An empty or custom namespace
fails inspection and collection once the exporter exposes its families.
Configure Basic Auth manually for protected endpoints.

StatLite maps completed responses to requests, exact 404, 4xx (including
404), and 5xx counters using the `endpoint`, `method`, and `status` labels.
Average latency uses interval deltas from these counters and the paired
duration histogram sum in seconds. When counts disagree, StatLite preserves
usable request and error counts and omits latency for the affected interval.
A panic that disconnects the client before sending a response contributes no
completed request or 5xx count.

StatLite accepts up to 256 selected request tuples per scrape. The exporter
must use route templates and a constant unmatched label to keep cardinality
bounded. With HTTP-only collection, a failed or empty scrape, a lost or
decreasing tuple, or a newly observed positive tuple resets the baseline.
The first 500 on an otherwise successful route can be omitted from Attention.
Detection can be delayed until a later error is counted in a valid interval,
and an isolated first 500 may never contribute to Attention. A restart can
escape detection if counters catch up between
polls.

## Optional Linux process metrics

Enable the actix-web-prom `process` Cargo feature and build for Linux.

```toml
actix-web-prom = { version = "=0.10.0", features = ["process"] }
```
Expose the unlabeled `process_start_time_seconds` and
`process_cpu_seconds_total` families alongside the HTTP families. StatLite
uses a valid start time for uptime and restart detection. CPU appears in
cores after two valid observations from the same process. Whole-second
CPU counter resolution can produce coarse values over short intervals.
With verified same-process continuity, the first newly observed 500 can
count in the interval. HTTP-only collection remains available without these
families.

For StatLite-only deployments, see the [Actix Web Metrics v1 recipe](../integrate/rust/actix-web.md).
