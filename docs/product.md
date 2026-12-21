# Product and architecture

## Product purpose

StatLite is a tiny self-hosted metrics dashboard for small applications and
VPS deployments, with Spring Boot Actuator as its primary application
integration. It also supports the fixed
[`statlite-metrics/v1`](statlite-metrics-v1.md) application profile, and
StatLite self-monitoring through the canonical `statlite-metrics/v1` profile.

Spring Boot Actuator is the reference integration for StatLite's integration
semantics and quality bar. Other supported integrations need to provide a
useful, documented contract; they do not need feature parity with Spring.

It is intended for solo developers and small teams that need practical
production visibility without operating Prometheus and Grafana. StatLite is a
focused production-support tool for understanding recent application and host
behavior around operational problems. It does not provide external uptime
guarantees or replace independent availability monitoring. It is not a general
observability platform.

## Product principles

StatLite prioritizes:

* a small, understandable product;
* low steady-state memory and CPU usage;
* explicit, maintainable implementation over framework-heavy abstraction;
* local SQLite storage;
* a small, closed set of supported runtime and framework targets rather than
  arbitrary metrics;
* a clean normalized boundary between collectors and the rest of the system;
* a simple, collector-neutral dashboard;
* systemd-friendly deployment; and
* practical production support over feature breadth.

The product is one small binary with simple YAML configuration, local history,
fixed integration boundaries, and a local-first dashboard.

StatLite must remain inexpensive enough to run on the small applications and
servers it monitors. New dependencies, background work, and sampling behavior
should be evaluated for their memory, CPU, disk, and network cost. Queries and
API responses should remain bounded as retained history grows. Dashboard
queries, including fallback paths, should use memory bounded by output
resolution rather than raw historical sample volume. Production defaults
should favor a small steady-state footprint. Label faster local-demo
settings clearly. Monitoring should not materially change the workload being
observed.

Every normalized metric must have a concrete dashboard, health, diagnostic, or
internal operational purpose. The core product favors low overhead, simple
semantics, and actionable defaults over comprehensive observability. Analytical
capabilities such as latency distributions and percentiles, high-cardinality
dimensions, arbitrary metrics or queries, richer aggregation, and deeper
historical analysis are outside the lightweight core and should be introduced
only in response to a clear product need, potentially using a more capable
architecture or tier. Proposals for new normalized metrics still require
explicit product and architecture review covering operational value, storage
and retention cost, dashboard behavior, and long-term compatibility.

New integrations expand source compatibility, not StatLite's normalized metric
vocabulary. Unknown framework or exporter metrics, arbitrary labels, route
dimensions, histogram buckets, and similar source-specific data remain
unsupported unless separately approved.

Application integrations should report application and runtime metrics they
can measure reliably. StatLite self-monitoring supplies basic host CPU,
memory, and disk signals for the host or execution environment visible to
StatLite. Framework helpers do not need to reproduce that sampling. This
provides useful visibility
for a small collocated VPS deployment without making StatLite a general host
monitoring system.

When prioritizing integrations, application-level HTTP signals have the
highest value: request volume, HTTP status and error rates (especially 4xx and
5xx), and latency. Health is also valuable when the target exposes an
authoritative health contract. Runtime and process metrics such as CPU, memory,
GC, threads, and goroutines are secondary signals and generally do not justify
prioritizing an integration by themselves. This is a prioritization guide, not
a requirement that every target expose every HTTP concept. Deliberate strategic
or runtime-focused targets can be exceptions when their constrained-environment
value is clear; any future target still requires a separate product decision.

### Metric vocabulary

Integrations map source measurements into StatLite's small, curated,
framework-independent [metric vocabulary](metrics.md) when their operational
meaning and units are compatible. Incompatible measurements are omitted.

## Supported integration boundaries

### Currently supported targets

See the [supported integrations](integrations.md#support-matrix) and
[configuration reference](configuration.md#targets) for the
available target types and their supported setups. Spring Boot Actuator
(`spring`) is the default target type. Caddy and Traefik observe HTTP traffic
at the proxy. Applications can also publish the fixed
[StatLite Metrics v1 contract](statlite-metrics-v1.md).

### Framework-first integration model

StatLite's public integration surface follows application runtimes and
frameworks rather than telemetry standards. Target types represent
technologies developers recognize and run. The support matrix lists the available integrations. Mentioning another technology
does not make it a planned target; a new target requires a separate product
decision, implementation, and certification.

Each target type owns its supported application setup, configuration and
connection behavior, compatibility inspection, normalization contract,
certification fixtures, documentation, and user-facing explanation. A valid
metrics endpoint alone is not a StatLite integration. StatLite must know which
application concepts the endpoint represents and how they can be normalized
safely.

Where an ecosystem lacks a stable framework-owned metrics contract, StatLite
may support one explicitly documented and tested library, configuration, and
metric setup. Certification applies only to that setup and contract, not to
arbitrary metrics emitted by the language or framework.

Prometheus/OpenMetrics, Micrometer, and similar metric technologies may be
shared internally by multiple target adapters. They are implementation
plumbing, not sufficient user-facing compatibility contracts. StatLite should
not expose a generic target merely because it can parse that target's wire
format, and it should not guess the semantics of arbitrary metric names or
middleware.

`statlite-metrics` remains a deliberate exception: it is StatLite's own small,
fixed producer contract for applications that choose to integrate directly. It
does not make third-party metric standards or arbitrary producer schemas into
public target contracts.

### Optional health capabilities

Application health and dependency or database health are optional target
capabilities. A target does not need to expose health to be a valid StatLite
integration, and metrics collection must not fail merely because a framework
has no health endpoint or health extension installed. A fixed producer
contract may define its own required status field, but that is not a universal
health prerequisite for target validity.

When a framework provides a reliable conventional health endpoint, its adapter
should use it automatically where practical. Framework conventions are the
default; an explicit health endpoint is an optional override for customized
layouts, not a requirement for normal setups. An absent capability is normal:
the corresponding status remains unavailable without noisy recurring warnings.
If a known or configured endpoint fails, StatLite may record a focused warning
for that poll while retaining independently valid metrics.

A real health response is authoritative for application or dependency health.
StatLite must not infer database or dependency health from generic process or
metrics reachability. A successful metrics scrape establishes that the target
is reporting to StatLite, but is not equivalent to framework aggregate health.
Spring Boot
Actuator health is normally an established part of the `spring` integration;
SmallRye Health for Quarkus, Micronaut management health, and health endpoints
for any future framework target remain optional capabilities. If Spring health retrieval
fails, StatLite retains independently usable metrics, leaves health
unavailable, and records a focused warning. A poll without any usable metric
sample remains a collection failure even when health responded.

Any future certified integration must omit application and database health
unless its supported contract provides an explicit authoritative signal.
Successful collection is reporting availability, not permission to synthesize
health.

### Dashboard status language

The dashboard's **App status** card gives a compact operational view of the
latest application signal. `UP` means either that the application reported
positive health or that StatLite is successfully receiving metrics without an
explicit health signal. A failed Spring Actuator health request with a
successful metrics collection shows `Health unknown`. `DOWN` means StatLite
cannot currently collect from the application. The card's hint identifies which
signal produced the status and shows the last reported health when collection
is failing.

| Current state | App status display |
| --- | --- |
| Successful collection with explicit positive health | `UP` |
| Successful Spring metrics collection with a failed Actuator health request | `Health unknown` |
| Successful collection without explicit health | `UP` |
| Successful collection with explicit negative health | `Unhealthy` with the source status |
| Current collection failure | `DOWN` |
| No completed poll | `Not reporting` |

These are presentation labels only. Health fields remain optional and preserve
only explicit source values; successful reporting, unavailable collection, and
not-yet-reporting remain the underlying collection concepts. A displayed `UP`
or `DOWN` derived from collection does not synthesize or persist application
health.

The **DB health** card shows `Not reported` in neutral gray when the integration
provides no database health signal. Reported healthy states are green; reported
non-healthy states use warning or error styling.

## Deployment topology

StatLite's small footprint, bounded metric set, and compact local SQLite history
make collocated monitoring practical without requiring a separate metrics
backend or monitoring host. Other deployment topologies are also valid when
they better fit the environment. Independent monitoring is appropriate when
external availability checks are required.

For a collocated deployment, choose targets from the
[integration support matrix](integrations.md#support-matrix) for the
application, process, or proxy signals you need. Configure
[`statlite-self`](configuration.md#statlite-self-monitoring) through
`/statlite/metrics` to monitor StatLite itself. The self response also
provides CPU and memory for the host or execution environment visible to
StatLite, plus capacity for the filesystem containing its SQLite database, so
one target presents StatLite's application, process, and host resources.
Those host measurements belong to the StatLite self target, not each
application target; consumers of per-target series should select it
separately for trends in StatLite's visible environment.

Host fields in `statlite-metrics/v1` remain optional for applications that
deliberately expose the execution environment visible to their process. Those
values stay attached to the application target and can appear beside its
application and process charts; StatLite does not create a separate host
target.

A central StatLite instance cannot infer host resources for a remote
application. For remote host visibility, the application must emit optional
host fields, or another StatLite instance must run on that host.

## Resource profile

StatLite is designed for resource-constrained deployments, including small VPS
instances. Current macOS and Linux measurements show about 15 MiB of idle RSS
for the standalone StatLite process. This is an observed idle baseline, not a
maximum-memory guarantee or SLA. Memory usage can increase temporarily during
intensive historical queries.

## Normalized collection model

Collectors keep source-specific response formats inside their adapters. The
rest of the system operates on normalized concepts such as:

* application health;
* dependency or database health when available;
* process start time and uptime;
* restart signals;
* request, `404`, `4xx`, and `5xx` counters;
* accumulated request time for deriving average latency;
* runtime memory;
* CPU usage;
* poll status; and
* collector warnings and errors.

Application health, database health, poll status, and reporting availability
remain distinct. Health fields preserve optional source values, poll status
records whether collection succeeded, and the dashboard derives reporting
availability from the latest poll and monitor state. For quick scanning, the
dashboard presents successful reporting as `UP` when explicit application
health is absent, or as `Health unknown` if the Spring Actuator health
request failed. A current collection failure displays as `DOWN`. The App
status hint identifies the signal source. These labels do not synthesize
application health: the underlying collection states remain reporting,
unavailable, or not yet reporting.

Source-specific metric names should not leak into storage or primary dashboard
paths. For example, Actuator and StatLite Metrics fields are mapped to shared
internal concepts such as `http_requests_total`, `http_4xx_total`,
`http_request_time_total_seconds`, `process_cpu_usage`, and
`runtime_heap_used_bytes`. Those names are adapter and normalized-model
details, not additional producer protocols.

The dashboard should remain coherent across collector types. If a collector
cannot provide a concept, it leaves that concept unavailable and records a
warning when the missing data is useful for diagnosis.

## Poll and storage model

One polling cycle produces one logical collection result. StatLite stores one
poll/snapshot record for that cycle, with all metric samples observed together
linked to the same poll. Collector warnings and errors are associated with the
poll as events.

Metric samples are stored as raw normalized values. Raw samples are the source
of truth. Derived counter deltas are computed at query time, and negative
counter deltas are never displayed.

The durable model therefore separates:

* target identity and configuration;
* detected application runs;
* one poll record per collection cycle;
* raw counter and gauge samples linked to that poll; and
* warning and error events linked to that poll.

This is a normalized internal collection model, not a general scrape format or
query language.

## Counters, gauges, and derived values

Counters are cumulative values that normally reset when the monitored process
restarts. Gauges are sampled directly at each poll. Request and error charts
use query-time deltas from cumulative counters.

Average latency is derived from the request-time counter delta divided by the
request-count counter delta for the same interval. If either delta is missing
or unusable, the average remains absent rather than becoming zero. Gauges such
as runtime memory and CPU are not delta-computed.

Chart-scale aggregation, where used for longer ranges, is also derived from
the query result; it does not replace the raw stored samples.

## Restart and reset behavior

Process start time is the strongest restart signal when a collector provides
it. StatLite also considers a decrease in process uptime and decreases in
multiple core cumulative counters. A poll failure followed by a lower core
counter is another fallback signal.

Each successful collection is associated with a detected application run when
possible. Counter deltas do not cross detected process runs, so the first
sample after a detected restart does not produce a misleading delta.

An isolated counter decrease may be a metric-level reset or anomaly rather
than a full process restart. In that case the affected delta is omitted while
unaffected counters can continue to be evaluated. Negative deltas are never
shown.

Restart detection occurs during polling, not in real time. A restart between
polls may therefore be detected on the next successful poll and can lag by
approximately one polling interval. The dashboard can distinguish the
application process start time, when available, from the time StatLite records
the restart event.

## Partial collection behavior

Missing optional metrics do not fail an otherwise useful poll. If an optional
value is invalid, valid samples remain available and the collector records a
warning. Complete target fetch failures, such as an unreachable target or a
failed required HTTP request, are different from optional metric omissions and
are recorded as poll errors.

Warnings and errors remain visible through the stored collector events and
dashboard views. Missing, stale, or unavailable data should be shown clearly
rather than silently represented as zero.

## Dashboard scope

The dashboard presents a small set of normalized concepts:

* application and dependency health;
* uptime and detected restarts;
* polling status, including recent successes and failures;
* requests and HTTP errors;
* average latency;
* runtime memory;
* CPU usage; and
* recent collector events.

Attention highlights significant application degradation that may occur even
when application status reports UP. It evaluates existing normalized metrics
on demand during dashboard refreshes, without background workers or additional
metric collection. Attention is enabled by default and can be disabled
globally. See the [Attention guide](attention.md) for thresholds, configuration,
and detailed behavior.

The dashboard covers the last hour, 24 hours, 7 days, 30 days, or 90 days.
Hover over a point on Requests, HTTP errors or Average latency to see its
chart interval when available. Otherwise, the tooltip shows the observation
timestamp. Both use local time. These labels leave aggregation and chart
resolution unchanged.
Counts remain sums of counter deltas and latency remains weighted by request
count. A bucket groups polls by timestamp and may contain gaps. Its edges
are clipped to the query window. For unaggregated points, the chart interval runs
from the previous point to the current one. The first point shows only its
timestamp. If a poll omitted a counter, its delta may cover a longer period
than the chart interval.

The dashboard flags request and error deltas that span more than 1.5 times
the current polling interval. Latency shares the request flag when an
average is available. In an aggregated bucket, the hint appears only if
the flagged delta starts before the displayed bucket start. These hints
are advisory. Delays, sampling and changes in polling frequency can also
produce longer spans.

The dashboard is intentionally simple, local-first, and collector-neutral.

The 7-day, 30-day, and 90-day charts normally sample the first and last polls
for each application run in each UTC bucket. Bucket widths are 30 minutes
for 7 days, 2 hours for 30 days, and 6 hours for 90 days.
Gauges can miss intermediate spikes. Request and error counts, their placement
in time, and average latency can differ from raw-history calculations when
skipped polls contain missing counters or resets within the same application
run. These charts are approximate overviews. Latest values and current disk
readings retain native sample and counter-baseline semantics. Aggregation
behavior for the 1-hour and 24-hour views remains unchanged, and raw stored
samples remain authoritative.
If frequent restarts or failed-poll groups push the selection above 4,096 poll
IDs, the dashboard streams raw polls in chronological order and aggregates
them into the same chart buckets as it reads. This fallback keeps memory
bounded by chart resolution without holding the full series in memory.

## Non-goals

The current product scope does not include:

* a generic Prometheus or OpenMetrics target and arbitrary scrape ingestion;
* arbitrary metric definitions;
* labels or a custom dashboard builder;
* logs or traces;
* a Kubernetes-first architecture;
* distributed storage;
* a general-purpose query language;
* a plugin system; or
* a full alert-management platform.

These boundaries keep StatLite useful as a small production-support tool
without turning it into a general observability platform.

## Future direction

Future extensions may include additional focused runtime and framework
integrations, optional alerting, or rebuildable query acceleration if real
usage justifies them. Such possibilities are non-binding until implemented and
certified; concrete work belongs in GitHub issues and must preserve the
product's small, understandable core.

First-class `go` and `gin` targets are deferred. For standard
`net/http` and Gin applications, the preferred integration is a copy-paste,
application-owned [`statlite-metrics/v1`](statlite-metrics-v1.md) endpoint with
`type: statlite-metrics`. Its process-local counters support concurrent
requests within one process, but they do not aggregate across multiple
processes or replicas; such deployments need application-owned shared
aggregation, or a stable endpoint and separate StatLite target for each
process.

The `feature/go-targets` branch remains useful as a research/base branch for
bounded Prometheus/OpenMetrics adapters. Native Caddy support has its own
exact-host contract. Reusing its
plumbing does not make a Go target, Gin target, or generic Prometheus target
planned or supported.
