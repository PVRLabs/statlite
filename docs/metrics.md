# Metric vocabulary

This reference describes the fixed metrics StatLite currently collects, stores,
and derives. Availability depends on the integration and the fields the source
publishes. The [integration guides](integrations.md) describe supported setups;
[StatLite Metrics v1](statlite-metrics-v1.md) defines the producer JSON contract,
and [API v1](api.md) defines the supported external read API.

## Names and surfaces

A producer field, normalized sample, chart value, and public API field can have
different names or units. For example, v1 `requests_total` becomes a stored
`http_requests_total` counter, then a query-time request delta, exposed as
`requests`. A normalized sample contains a `key`, `kind` (`counter` or `gauge`),
`value`, and optional `unit`. SQLite retains these raw normalized observations
as the authoritative history for each poll.

Internal dashboard/debug routes can expose normalized samples. They are not
part of the supported external API contract, but existing names are retained.

## Current normalized samples

Units in this table are the strings emitted by current adapters. A historical
sample can lack a unit. Missing observations are unavailable, not zero.

| Sample key | Kind | Unit | Meaning and operational use |
| --- | --- | --- | --- |
| `http_requests_total` | counter | `requests` | Cumulative completed HTTP requests; deltas show observed request volume. |
| `http_404_total` | counter | `requests` | Cumulative HTTP 404 responses; helps identify missing resources or incorrect paths. |
| `http_4xx_total` | counter | `requests` | Cumulative HTTP 400–499 responses, including 404; helps identify client/request failures. |
| `http_5xx_total` | counter | `requests` | Cumulative HTTP 500–599 responses; helps identify server failures. |
| `http_request_time_total_seconds` | counter | `seconds` | Cumulative request duration; paired request-count deltas yield average latency. This is not elapsed wall time or a maximum latency. |
| `process_cpu_usage` | gauge | `ratio` for JVM adapters; `cores` for v1, FastAPI, Django, Flask, Express, Fastify, Hono, and process-enabled Axum and Actix Web | Process CPU consumption. The unit depends on the source; see CPU interpretation below. |
| `jvm_heap_used_bytes` | gauge | `bytes` | JVM heap currently used, summed over heap pools; helps track heap pressure and growth. |
| `runtime_heap_used_bytes` | gauge | `bytes` | Producer-defined current process memory, such as managed heap, traced allocations, or RSS. Use it to track trends within one integration. |
| `process_start_time` | gauge | `unix_seconds` | Process start as Unix seconds, potentially fractional; also sets process-start metadata used to identify restarts. |
| `process_uptime` | gauge | `seconds` | Process uptime where supplied; a decrease is a restart-detection signal. It is stored but is not a chart series. |
| `host_cpu_usage` | gauge | `ratio` | Fraction of visible host CPU capacity in `[0, 1]`; helps identify host CPU pressure. |
| `host_memory_used_bytes` | gauge | `bytes` | Used memory visible to the producer; used with total memory to derive utilization. |
| `host_memory_total_bytes` | gauge | `bytes` | Total memory visible to the producer. |
| `host_disk_used_bytes` | gauge | `bytes` | Used capacity of the selected filesystem; used with total capacity to track space pressure. |
| `host_disk_total_bytes` | gauge | `bytes` | Total capacity of that filesystem. |

Health status, database health, poll status, and collector warnings/errors are
separate signals, not numeric metric samples. Successful collection does not
create an application-health measurement when the source provides none.

## Source mappings and availability

### StatLite Metrics v1

All numeric fields below are optional. An omitted field does not become zero.
The same mappings apply to documented application producers and StatLite's own
`/statlite/metrics` endpoint when collected as a target.

| Producer field | Normalized sample |
| --- | --- |
| `metrics.requests_total` | `http_requests_total` |
| `metrics.responses_404_total` | `http_404_total` |
| `metrics.responses_4xx_total` | `http_4xx_total` |
| `metrics.responses_5xx_total` | `http_5xx_total` |
| `metrics.request_duration_seconds_total` | `http_request_time_total_seconds` |
| `metrics.process_cpu_usage` | `process_cpu_usage`, unit `cores` |
| `metrics.runtime_heap_used_bytes` | `runtime_heap_used_bytes` |
| `metrics.uptime_seconds` | `process_uptime` |
| `metrics.host_cpu_usage` | `host_cpu_usage` |
| `metrics.host_memory_used_bytes`, `metrics.host_memory_total_bytes` | Same keys |
| `metrics.host_disk_used_bytes`, `metrics.host_disk_total_bytes` | Same keys |
| `started_at` | `process_start_time` and process-start metadata |

`metrics.request_duration_seconds_max` is accepted for producer compatibility
but ignored by collection. It produces no normalized sample, stored metric, or
chart. Application and database status fields become separate health metadata.

### Spring Boot Actuator

The metrics endpoint uses `http.server.requests` COUNT for request totals,
TOTAL_TIME for duration totals, and status-filtered COUNT measurements for
404/4xx/5xx totals. Runtime mappings are:

| Actuator source | Normalized sample |
| --- | --- |
| `jvm.memory.used`, filtered to `area:heap`, VALUE | `jvm_heap_used_bytes` |
| `process.cpu.usage`, VALUE | `process_cpu_usage`, unit `ratio` |
| `process.start.time`, VALUE | `process_start_time` and process-start metadata |
| `system.cpu.usage`, VALUE | `host_cpu_usage`, only with host collection enabled |
| `disk.total` minus `disk.free`, VALUE | `host_disk_used_bytes`, only with host collection enabled |
| `disk.total`, VALUE | `host_disk_total_bytes`, only with host collection enabled |

### JVM Prometheus endpoints

Spring Boot's Prometheus source and the explicit Quarkus and Micronaut adapters
consume a bounded set of families, not arbitrary Prometheus metrics.

| Source family | Normalized sample |
| --- | --- |
| `http_server_requests_seconds_count` | `http_requests_total` plus status-derived 404/4xx/5xx counters |
| `http_server_requests_seconds_sum` | `http_request_time_total_seconds` |
| `jvm_memory_used_bytes{area="heap"}` | `jvm_heap_used_bytes`, summed over heap pools |
| `process_cpu_usage` | `process_cpu_usage`, unit `ratio` |
| `process_start_time_seconds` | `process_start_time` and process-start metadata |
| `process_uptime_seconds` | `process_uptime`, Quarkus and Micronaut only |
| `system_cpu_usage` | `host_cpu_usage`, Spring only with host collection enabled |
| `disk_total_bytes` minus `disk_free_bytes` | `host_disk_used_bytes`, Spring only with host collection enabled |
| `disk_total_bytes` | `host_disk_total_bytes`, Spring only with host collection enabled |

Spring does not collect host memory or uptime through these adapters.
Quarkus and Micronaut do not infer host metrics. Their adapters validate required
HTTP labels and matching count/sum identities before emitting duration totals;
Spring has its own source-specific normalization rules. See the
[Quarkus](targets/quarkus.md), [Micronaut](targets/micronaut.md), and
[Spring Boot](targets/spring.md) guides for integration behavior. HTTP meters
may be absent before requests are recorded. Source labels and histogram buckets
are not retained as arbitrary query dimensions.

## CPU interpretation and chart units

JVM `process_cpu_usage` is a ratio in `[0, 1]`. A ratio of `0.25` represents
25% of the capacity used by the source's denominator. StatLite does not discover
or change that denominator.

StatLite Metrics v1, FastAPI, and Django use `process_cpu_usage` for logical CPU equivalents: CPU
time consumed per elapsed wall time. `0.25` means one quarter of a logical CPU;
`2.75` means 2.75 logical CPUs. These values are not fractions of total capacity.
Converting them to a capacity ratio requires a known denominator that StatLite
does not collect.

Each target's CPU chart uses one unit based on its configured integration:
JVM/Micrometer targets display normalized utilization as a percentage; StatLite
Metrics v1, FastAPI, Django, Flask, Express, Fastify, Hono, and process-enabled Axum and Actix Web targets display logical
CPU consumption in cores. For example, a JVM ratio of `0.25` displays as `25%`,
and v1 consumption of `2.75` displays as `2.75 cores`. The CPU axis and tooltip
use that unit for the whole chart.

Stored CPU samples whose explicit unit conflicts with the chart unit are
excluded before chart averaging, with a notice. Other metrics remain available.
Samples without a stored unit use the configured integration's expected unit;
a notice identifies that assumption. This preserves ordinary historical JVM
charts and interprets ordinary v1 history in cores. It cannot establish the
original meaning of missing-unit samples if a target changed representation.
Targets switching CPU representations are not rendered as mixed-unit charts.
Long-range charts retain their existing endpoint sampling; notices describe the
CPU observations read for that chart, including its native latest point.

The public API keeps its existing values and unit-agnostic aggregation for
compatibility. See the [API CPU field description](api.md) for that contract.

## Runtime memory interpretation

The derived `heap_used_bytes` series prefers a gauge named
`runtime_heap_used_bytes` in each poll and otherwise falls back to a
`jvm_heap_used_bytes` gauge. The public API names this value
`runtime_memory_bytes`. It does not add the two samples together.

| Integration | Process memory measurement |
| --- | --- |
| Java | JVM heap used |
| Node.js | V8 heap used |
| Python | Traced Python allocations, where available |
| Go | Current allocated Go heap |
| Linux Axum and Actix Web Metrics v1 | Process RSS from Linux `VmRSS` |

These measurements describe trends within a consistent setup. Their different
scopes make their values unsuitable for comparing memory consumption across
runtimes. Keep the measurement consistent when reconfiguring a target.

Host memory and disk values describe the execution environment and filesystem
visible to the source. Containers can expose a different scope from the physical
host. Host measurements are lightweight operational estimates.

## Derived series and display values

Raw counters remain cumulative in storage. Queries calculate nonnegative
deltas from earlier samples in the same application run. Missing baselines,
resets, or run changes leave a delta unavailable. Average latency requires
positive request volume and matching request-count/duration baselines. A zero
request delta therefore has no average latency. Missing samples and failed polls
do not fabricate measurements.

| Derived concept | Internal series field | Display or public API representation |
| --- | --- | --- |
| Request volume | `requests` | Counter delta; public minute buckets sum available deltas. |
| Response errors | `http_404`, `http_4xx`, `http_5xx` | Counter deltas; API v1 exposes 4xx/5xx counts with paired-coverage rules. |
| Mean request latency | `average_latency_seconds` | Dashboard milliseconds; API `avg_latency_ms`, with `latency_requests` indicating covered requests. |
| Runtime memory | `heap_used_bytes` | Dashboard bytes / 1024² (labeled MB); API `runtime_memory_bytes` in bytes. |
| Process CPU | `process_cpu_usage` | Dashboard percentage for JVM ratios or cores for v1, FastAPI, Django, Flask, Express, Fastify, Hono, and process-enabled Axum and Actix Web; see chart-unit rules and the API field description. |
| Host CPU | `host_cpu_usage` | Ratio in series/API; percentage on dashboard. |
| Host memory | `host_memory_used_bytes`, `host_memory_total_bytes`, `host_memory_usage` | Usage ratio requires a valid pair with `0 <= used <= total` and `total > 0`. API exposes the usage ratio. |
| Host disk | `host_disk_used_bytes`, `host_disk_total_bytes`, `host_disk_usage` | Same pair validation; API exposes the usage ratio. |

Chart downsampling sums counter deltas, averages available gauges, and weights
latency by its matching requests. API v1 groups observations into occupied UTC
minute slots with its documented coverage rules. Neither operation creates
missing observations. A long-gap counter delta belongs to the end poll's slot;
it is not distributed over unobserved time. See [API v1](api.md) for exact field,
coverage, and freshness semantics.

## Caddy HTTP source

[Caddy 2.11.4](targets/caddy.md) maps paired per-host duration count/sum tuples
for `handler="subroute"` and exactly one server into the five existing HTTP
counters: requests, 404, 4xx (including 404), 5xx (including proxy-generated 502),
and total request time in seconds. Average latency is measured at Caddy.
Application health, start time, and resources are unavailable. Known continuity
breaks create anonymous baselines with no cross-boundary delta or app restart.
See the guide for exact mappings, initial missing metrics, and sampling limits.

## Traefik service HTTP source

The [Traefik profile](targets/traefik.md) selects one exact provider-qualified service, such as
`alpha@file`, from the configured Prometheus metrics URL. It uses
`traefik_service_requests_total` for requests and exact HTTP status classes.
Code 404 also contributes to 4xx. Code 0 contributes to requests and has
unknown status. The profile uses the service duration sum in seconds when
every count and sum pair has the same full labels as its request counter and
the counts match. Router and entrypoint traffic are outside the service
population. Backend health, CPU, heap, and process start are unavailable.

Typed inspection reports partial compatibility when it recognizes Traefik
but has yet to observe request metrics for the selected service. The target
shows DOWN once polled and until those metrics are observed. This collection
status alone cannot establish a backend outage. Check the exact service name
and per-service metrics, then send a request through the service.

The collector keeps at most 256 request tuples and 256 duration tuples for
the selected service. Exceeding the request limit fails collection. Exceeding
the duration limit suppresses latency and preserves valid request metrics.
A failed scrape or an absent request population clears the baseline. Missing
tuples, counter drops, selector changes, observable proxy restarts and
configuration reloads start a fresh request baseline. An unrelated reload
can also leave a gap in HTTP metrics and reduce Attention coverage.

Traefik 3.8.0 creates each service request tuple from zero on first use and
removes retired service tuples during configuration cleanup. StatLite includes
a new tuple's positive count in the interval when both scrapes observe the same
valid proxy start time and configuration reload counter and the existing
population remains continuous. This includes the first occurrence of a 5xx
status. If either signal is unavailable, a new positive tuple starts a fresh
baseline. A first observation of zero contributes zero.
[Service instrumentation](https://github.com/traefik/traefik/blob/v3.8.0/pkg/middlewares/metrics/metrics.go#L157-L166)
[Prometheus collector](https://github.com/traefik/traefik/blob/v3.8.0/pkg/observability/metrics/prometheus.go#L354-L404)

Traefik updates the request counter and the duration histogram separately.
A scrape between the updates can see a temporary count mismatch and omit
latency while preserving valid HTTP counts. Latency resumes after two
consecutive compatible observations. The proxy start time
is only a counter continuity signal. If a counter resets and regrows between
polls without a detectable exporter identity or scope change, the reset is
unobservable. A reload may briefly leave the old service labels visible.


## FastAPI HTTP and process metrics

The `fastapi` target reads the default
`prometheus-fastapi-instrumentator` metrics from one application process or
from the [shared registry for two Uvicorn workers](targets/fastapi.md#two-uvicorn-workers-with-a-shared-registry).
It maps completed responses from `http_requests_total`, including
unmatched routes labelled `handler="none"`. Status groups contribute to
4xx and 5xx. Exact 404 is available with
`should_group_status_codes=False`.

StatLite excludes the metrics route from the request and labelled duration
populations using the configured URL path. For a path-rewriting proxy,
exclude the internal scrape handler at the exporter and use an external
path that matches no application handler label. The labelled duration count
and sum must pair by handler and method, and each duration count must match the
scoped request count. A mismatch leaves latency unavailable while preserving
HTTP counts. The collector uses the unlabelled high-resolution histogram
signature for typed recognition alone. Before application traffic, HTTP
capabilities can be unavailable.

When available, `process_start_time_seconds` identifies the process lifetime
and supplies process uptime. StatLite derives process CPU in cores from
`process_cpu_seconds_total` growth over elapsed time across consecutive
observations of that lifetime. Heap is unavailable. The shared registry
provides HTTP counters and duration without process CPU or restart identity.

The collector bounds request and duration state to 256 tuples each.
Request overflow fails collection. Duration overflow leaves latency
unavailable. A changed process start, scrape failure, or disappeared or
decreased request tuple starts a fresh request baseline. A new positive
request tuple also starts a fresh baseline when process identity is
unavailable. Undetected counter resets can occur if counters regrow between
polls without an observable identity change.

## Django HTTP and process metrics

The `django` target reads django-prometheus metrics. Both modes derive
requests, exact 404, 4xx, and 5xx from the same
completed-response counters, including responses for unmatched URLs.

- `inline` uses the status, view, and method counters and excludes
  `view="prometheus-django-metrics"`. Average latency is unavailable.
- `separate` uses the status counters and the unlabelled outer duration
  histogram. The histogram count must match the completed-response total
  at both ends of a stored interval. Missing or mismatched duration
  counters leave HTTP counts available. Observing the inline metrics view
  makes the endpoint incompatible with this mode.

The per-view histogram can record an unhandled exception twice. StatLite
excludes it from average latency in both modes. Compatible process metrics
supply uptime, restart detection, and CPU in cores. Heap is unavailable.
The collector tracks at most 256 response tuples. After a failed scrape,
process restart, or missing or decreased tuple, it starts a fresh request
baseline. A new positive tuple also starts a fresh baseline when process
identity is unavailable.

The [two-worker Gunicorn configuration](targets/django.md#two-gunicorn-workers-with-a-shared-registry)
uses a shared Prometheus registry. Both modes provide deployment-wide HTTP
counts and Attention across worker replacement. Only `separate` mode
provides average latency. The shared registry omits process CPU and restart
identity, so a fresh baseline can create a gap in HTTP and Attention coverage.

## Flask HTTP and process metrics

The `flask` target reads the default prometheus-flask-exporter metrics.
StatLite derives requests, exact 404, 4xx,
and 5xx from the completed statuses in `flask_http_request_total`.
The exporter counts unhandled exceptions as 500 responses and excludes
its own metrics endpoint by default.

Latency requires matching histogram counts and sums for every
method, concrete path, and status tuple. The summed path counts must match
the request counts for each method and status. The collector tracks up to
256 request tuples and 256 duration tuples. Exceeding the duration limit,
losing a duration series, or observing inconsistent duration counters leaves
latency unavailable while preserving valid HTTP totals. Stored latency
resumes after two consecutive compatible observations.

Compatible process metrics supply uptime, restart detection, and CPU in
cores. Heap and application health are unavailable.

The [two-worker Gunicorn configuration](targets/flask.md#two-gunicorn-workers-with-a-shared-registry)
preserves completed-response counters and duration histograms across worker
replacement. The shared registry provides HTTP counts, Attention, and
matching average latency. It omits process CPU and restart identity.
A new positive method/status tuple, a visible reset, or a failed scrape
requires a fresh baseline and can leave a gap in the derived series.

## Express HTTP and process metrics

The `express` target reads the default `express-prom-bundle` histogram from
one Node.js process. Its `http_request_duration_seconds_count` tuples use
exact `status_code` labels. StatLite derives requests, exact 404, 4xx, and
5xx from those counts. This includes unmatched 404s and unhandled
exceptions that return 500. The bundle excludes its own scrape traffic by
default.

Latency uses the matching `http_request_duration_seconds_sum` values in
seconds. Missing or inconsistent sums leave latency unavailable while
preserving valid request totals. A failed scrape, disappeared or decreased
count, or detected restart starts a new counter baseline. A new positive
status tuple also starts a new baseline when process identity is unavailable.

The bundle's optional default metrics supply CPU in cores, V8 heap used in
bytes, and a process start timestamp rounded to a whole second. CPU
requires two consecutive observations from the same process. The bundle's
`up` gauge does not report application health. Use a single process with
the default histogram labels. Summary mode, grouped statuses, custom
labels, and worker aggregation are outside this profile.

## Fastify HTTP and process metrics

The `fastify` target reads the default `fastify-metrics` duration histogram
from a single process. It uses the same `method`, `route`, and exact
`status_code` tuples for completed requests, 404s, 4xx, 5xx, and paired duration
sums in seconds. The collector ignores the summary and excludes the route that
matches the configured metrics URL path from all HTTP measurements. Use the
direct exporter URL with its Fastify route path.

The default exporter tracks registered routes, including handlers that return
404. Use `registeredRoutesOnly: false` to include unmatched URLs as
`route="__unknown__"`. Until such a response is observed, inspection and
collection report that unmatched-route coverage is unverified. Attention uses
5xx and request totals from the same observed route population.

Process metrics supply CPU in cores, V8 heap used in bytes, and process start
for uptime and restart detection. Application health and cluster-wide metrics
are unavailable.

## Hono HTTP and process metrics

The `hono` target reads the default `@hono/prometheus` duration histogram
from one Node.js process. It pairs counts and sums on `method`, `route`,
`status`, and `ok`, and classifies errors using the exact numeric status.
It excludes the configured scrape route from each HTTP measurement, so
Attention uses the same application population for requests and server errors.
See the [Hono target guide](targets/hono.md) for setup and runtime metrics.


## Native PHP and Rust HTTP metrics

Laravel, Axum, and Actix Web map completed responses to request, exact 404,
grouped 4xx, and grouped 5xx counters. Symfony maps its aggregate histogram
count to requests and its grouped counters to 4xx and 5xx. Its exporter
excludes OPTIONS and provides no exact 404 count. Average latency uses
interval deltas from paired counts and cumulative duration sums. An
unreconciled or discontinuous population can suppress an interval.

Axum and Actix Web can also report process uptime and CPU in cores from
valid Linux process start and cumulative CPU observations for one process.

[Laravel](targets/laravel.md) · [Symfony](targets/symfony.md) ·
[Axum](targets/axum.md) · [Actix Web](targets/actix.md)
