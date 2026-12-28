# Changelog

This file summarizes the main user-facing changes in each StatLite release.
GitHub release notes use the matching version section, with commit history as
a fallback when a section is missing.

## v0.11.3 (2026-12-28)

- Fix handling of Prometheus text comments and OpenMetrics directives.
- Reduce redundant dashboard work and reuse metric buckets for historical queries.
- Add a SvelteKit Metrics v1 integration recipe and demo.

## v0.11.2 (2026-12-22)

- Indicate extended measurement intervals in HTTP chart tooltips when gaps in
  counter observations span multiple polling intervals.
- Add ntfy notifications and shared scheduled alert examples for the API
  automation scripts, alongside the existing Telegram example.

## v0.11.1 (2026-12-18)

- Add an optional `server` selector for Caddy targets that share a hostname.
- Show local time ranges when hovering over requests, HTTP errors and average
  latency. Chart help explains how incomplete polls can affect these intervals.
- Add a Python Bottle Metrics v1 recipe and demo, and improve dashboard labels
  for Bottle and Laravel.
- Expand Docker Compose and VPS deployment guidance, add a Spring Boot Compose
  demo and preserve the selected version in the systemd installation example.

## v0.11.0 (2026-12-14)

- Add a 90-day dashboard range for viewing long-term trends.
- Recognize Next.js in the dashboard and show labels for custom Metrics v1 producers.

### Performance

- Refresh dashboard history according to the selected range. The 1h and 24h
  charts refresh every 30 seconds, 7d every minute, 30d every two minutes, and
  90d every five minutes. Current status, latest readings, Attention, and
  recent events still refresh every 30 seconds.
- Automatically upgrade existing databases to schema v4, adding a SQLite
  index for faster historical dashboard queries. On a single-vCPU Linux VM
  with 512 MiB RAM and no swap, median warm 90-day query latency fell from
  503 ms to 58 ms (8.7× faster) compared with the optimized reader. CPU
  time per query fell 88%, and idle service RSS was 12.2 MiB before
  and 12.3 MiB after. The 90-day charts retained six-hour buckets and matched
  the baseline chart results.
- Stream long-range dashboard queries that exceed the poll selection limit
  into chart buckets. This bounds memory use by chart resolution even when
  the fallback reads every poll in the range.
- Parse each poll timestamp once when reading multiple metrics from that poll.
- Reduce bytes allocated per dense dashboard series by about 74% in a
  benchmark with 4,096 matching polls. HTTP metrics aggregation made about
  97% fewer allocations for an hour of one-second request samples.
- Reduce unnecessary chart allocations and repeated scans for available
  metrics. In Chromium with 90 days of synthetic history, formatting 360 tick
  labels took 97% less time. Synchronous rendering of all six charts,
  including tick formatting, took 62% less time.

Results from focused benchmarks vary by dataset and environment. Allocation
figures measure bytes or allocation counts per operation, not peak memory.
Chart timings exclude network requests and subsequent browser paint.

## v0.10.0 (2026-12-09)

- Add native [Laravel](docs/targets/laravel.md), [Symfony](docs/targets/symfony.md),
  [Axum](docs/targets/axum.md), and [Actix Web](docs/targets/actix.md) monitoring
  with typed inspection, HTTP request and error counts, and average latency.
  The Rust targets can also report Linux process CPU and uptime.
- Add lightweight Metrics v1 guides and demos for
  [Axum](docs/integrate/rust/axum.md) and [Actix Web](docs/integrate/rust/actix-web.md).
- Show the instrumentation recipe in the dashboard for Metrics v1 targets.
- Document [NestJS native monitoring](docs/integrate/node/nestjs.md),
  [Spring Boot 2.7 Actuator setup](docs/quickstart-spring.md#monitor-an-existing-spring-boot-27-app),
  and shared-registry setups for Flask and Django.

- Add a [Vue/Nuxt Metrics v1 guide](docs/integrate/node/vue-nuxt.md) and runnable
  demo for a persistent Nuxt Node.js server, with measured instrumentation
  overhead and static hosting guidance.

## v0.9.1 (2026-12-02)

- Added native [Hono](docs/targets/hono.md) monitoring for a single Node.js
  process using `@hono/prometheus`. Configure the target with `statlite inspect`.
- Added StatLite Metrics v1 guides and runnable demos for
  [TanStack Start](docs/integrate/node/tanstack-start.md) and
  [AdonisJS](docs/integrate/node/adonisjs.md).
- Restored concise chart tooltips and added dashboard examples to the
  [Django](docs/targets/django.md) and [Express](docs/targets/express.md) guides.

## v0.9.0 (2026-12-01)

- Added native Prometheus monitoring for [Traefik](docs/targets/traefik.md),
  [FastAPI](docs/targets/fastapi.md), [Django](docs/targets/django.md),
  [Flask](docs/targets/flask.md), [Express](docs/targets/express.md), and
  [Fastify](docs/targets/fastify.md). Use `statlite inspect` to check endpoint
  compatibility and generate configuration. Existing Metrics v1 recipes remain
  supported.
- Monitor a single Traefik service per target. StatLite tracks request counts,
  HTTP errors, and average latency, and handles counter boundaries when the
  proxy reloads or restarts.
- Document a shared Prometheus registry for FastAPI HTTP metrics with two
  Uvicorn workers, alongside the single-worker setup.
- Clarified how the dashboard displays request counts across intervals and
  documented [chart behavior](docs/dashboard.md). Reduced allocations when
  downsampling long dashboard ranges.

## v0.8.0 (2026-11-25)

- **Dashboard Attention** highlights elevated HTTP 5xx rates even while an
  application reports UP. The strip shows the error rate, request counts, and
  evaluation window. Expand it for details or dismiss it for the current page
  session. Attention is enabled by default for supported targets and can be
  configured or disabled globally. See the [Attention guide](docs/attention.md).

- Run the public Micronaut integration checks on Micronaut 5 and update the
  runnable demo and setup guide.

## v0.7.3 (2026-11-20)

- Show `Health unknown` for Spring targets when metrics collection succeeds
  but Spring Actuator health cannot be retrieved.
- Update Go to 1.27.4, bundled Chart.js to 4.6.1, and the SQLite driver to
  v1.62.0 (SQLite 3.54.1).

## v0.7.2 (2026-11-12)

- Show units in the average latency and disk chart titles.
- Use GHCR in container installation examples and clarify deployment security,
  remote access, and memory usage with multiple targets.
- Update monitoring comparisons and link the OpenTelemetry memory experiment.

## v0.7.1 (2026-10-28)

- Added a Windows 10+ amd64 preview zip with `statlite.exe`, a short Windows
  README and a ready-to-use self-monitoring configuration. Windows runs as a
  console application; local host CPU, memory and disk metrics remain unavailable.
- Clarify first-run self-monitoring setup for binary installs and keep Windows
  setup instructions in a dedicated guide.
- Added a Telegram health-notification recipe using the external API, with
  recovery notices and application health details.
- Require native Windows tests and lifecycle checks before release tagging.

## v0.7.0 (2026-10-23)

- Added first-class Caddy HTTP monitoring for one exact hostname per target,
  using native `per_host` metrics from Caddy 2.11.4. Existing charts show
  requests, HTTP errors, and average response time without application
  instrumentation. Collection success does not establish upstream application
  health; application runtime and dependency health remain unavailable.
- Added Caddy setup guidance for same-server and private Docker deployments,
  plus a public integration smoke journey covering traffic and host isolation.
- Preserve Caddy counter continuity through stored history, with gaps at
  detected resets and source changes rather than misleading traffic spikes.
- Display JVM CPU utilization as a percentage and Metrics v1 process CPU in
  cores. Explain assumed units for historical samples and omit samples with
  conflicting units. Handle host CPU counter boundaries safely.
- Clarify first-time setup and publish the metric reference and units.

## v0.6.1 (2026-10-16)

- Show process runtime charts for targets without HTTP metrics.
- Preserve the App status pill and explain dashboard API refresh failures.
- Update the bundled Chart.js to 4.5.0, purego to 0.11.1, x/sys to 0.49.0,
  and SQLite to 1.60.1 with matching libc 1.77.1.
- Added a [Javalin integration recipe](docs/integrate/java/javalin.md) for an
  application-owned `statlite-metrics/v1` endpoint using Javalin's Micrometer
  instrumentation.

- Publish verified multi-platform release images to Docker Hub alongside GHCR.
- Clarify native installation, first configuration, and integration setup.

## v0.6.0 (2026-10-05)

- Added first-class Micronaut monitoring with an explicit `micronaut` target,
  Micrometer Prometheus metrics, optional management health, and typed
  compatibility inspection. Certified Micronaut 5.2.11 as the primary runtime
  and retained Micronaut 4.9.9 support.
- Added a runnable Micronaut example and a public integration journey covering
  metrics, health, inspection, and restart boundaries.
- Preserved Micronaut health capability and restart detection through partial
  metrics failures, with independent application and database health reporting.
- Added canonical Spring, Quarkus, and Micronaut target references, a Python
  integration landing page, and clearer deployment and Metrics v1 guidance.

## v0.5.1 (2026-09-30)

- Improved 7-day and 30-day dashboard chart performance with bounded sampling.
  These charts are approximate overviews and can miss intermediate spikes or
  counter resets; raw stored history remains authoritative.
- Added `--raw-series` for troubleshooting chart optimizations by returning the
  full-resolution series within the effective requested range without dashboard
  sampling or aggregation.
- Added `statlite inspect URL --create-config PATH` and `--add-to-config PATH`
  to create a configuration or append one inspected target safely. Plain
  inspection stays read-only, and suggested targets use stable names based on
  type, host, and port.
- Added a compact Simplified Chinese README landing page.

## v0.5.0 (2026-09-25)

- Added a read-only external API v1 for target status, recent events, and bounded
  one-hour metrics, with runnable automation examples and end-to-end coverage.
- Migrated known SQLite v1 databases to schema v2, preserving history while
  recording target identity, application-run provenance, and effective poll
  source for new data.
- Improved dashboard status cards and charts, including clearer application,
  collection, database, and host-resource presentation.
- Added stricter startup configuration validation and clearer failure guidance.
- Fixed missing database-health presentation and refreshed dashboard screenshots
  and documentation.

## v0.4.3 (2026-09-22)

- Added first-class integration guidance and runnable examples for FastAPI,
  Django, Express, Go `net/http`, and Gin using StatLite Metrics v1.
- Added public integration journeys and tests covering the direct-v1 examples,
  with clearer monitoring boundaries and framework-selection guidance.
- Expanded the direct-v1 runtime baseline with process CPU and allocated Go
  heap signals, and clarified the process-local deployment model.
- Relative `storage.sqlite_path` values now resolve from the directory in the
  config path supplied to StatLite instead of the process working directory.
  For a symlinked config path, this is the link's directory, not its target's.
  When history exists only at the previous location, StatLite warns and
  continues with the new path without moving or opening the old database. Use
  an absolute path to keep a database at a fixed external location.

## v0.4.2 — 2026-09-15

- Added a StatLite favicon to the dashboard and expanded framework compatibility
  guidance.
- Corrected request response-status metrics and polished suggested configuration
  output from `statlite inspect`.
- Added a Spring Actuator integration smoke test and expanded CLI and server
  test coverage.

## v0.4.1 — 2026-09-09

- Added a TierHive deployment recipe with bootstrap, service lifecycle, and
  StatLite self-monitoring support.
- Corrected health-versus-reporting semantics, counter recovery, poll-identity
  delta handling, and request-weighted latency aggregation across collectors,
  storage, and the dashboard.
- Clarified dashboard integration guidance, SQLite path resolution, latency
  units, product documentation, and release-facing README links.

## v0.4.0 — 2026-09-03

- Added Quarkus monitoring through a bounded Micrometer
  Prometheus/OpenMetrics contract, with normalized HTTP, JVM, process, and
  restart metrics plus optional SmallRye Health and datasource status.
- Added `statlite inspect --type quarkus` for application base URLs and exact
  metrics endpoints. Conservative untyped inspection also recognizes Quarkus
  at its conventional `/q/metrics` location.
- Added Spring Micrometer Prometheus collection. Spring targets now use `url`,
  can select `auto`, `prometheus`, or `actuator` with `metrics_source`, and
  default to automatic compatible-source selection. The former
  `actuator_base_url` field remains available as a deprecated compatibility
  alias.
- Added `--no-poll` mode for viewing existing or copied SQLite history without
  contacting targets, applying retention cleanup, or advancing dashboard time
  beyond the newest stored poll.
- Added SQLite schema version tracking and tightened bounded metric parsing,
  normalization, event folding, idle-application handling, and dashboard status
  presentation. Dashboard target guidance and startup diagnostics were also
  improved, including the resolved SQLite database path and clearer `--no-poll`
  status messages.

## v0.3.0 — 2026-08-19

- Added `statlite inspect <application-url>` to discover supported Spring Boot
  Actuator and StatLite Metrics v1 applications and print validated target YAML.
  Inspection is bounded and read-only, works without an existing
  `statlite.yaml`, and reports actionable results for authentication,
  reachability, ambiguity, and unsupported applications.
- Improved Spring polling efficiency by deduplicating equivalent requests and
  coalescing repeated failures while preserving useful poll and restart state.
- Improved dashboard startup readiness so refresh behavior follows the active
  application run and handles transient empty or failed series more clearly.
- Added a low-resource monitoring guide and clarified resource expectations,
  metric governance, integration boundaries, historical coverage, and the
  recommended Go testing workflow.
- Expanded the Spring Actuator example and traffic recipe, including clearer
  status handling and configuration guidance.

## v0.2.3 — 2026-08-10

- Vendored Chart.js and Orbitron font assets into the dashboard so it renders
  without external CDN access, including in offline and air-gapped environments.
- Bounded historical series queries so long-range dashboard requests avoid
  scanning excessive retained history.
- Improved long-session dashboard behavior, including pausing refresh while the
  browser tab is hidden.
- Limited Spring Actuator responses to 1 MiB to keep collector memory use
  bounded.
- Updated polling defaults and examples to use 30-second intervals, with
  guidance for more resource-conscious production deployments.

## v0.2.2 — 2026-08-07

- Added the StatLite version to the dashboard header.
- Published multi-platform Docker images for `linux/amd64` and `linux/arm64`.
- Improved Python integration documentation and examples.

## v0.2.1

- Added the minimal multi-platform Docker image and Docker deployment documentation.
- Added optional Spring host metrics for CPU, memory, and disk usage.
- Improved the dashboard layout and host-resource visualization.
