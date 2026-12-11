# Configuration

Choose a target from the [support matrix](integrations.md). Each guide lists exporter prerequisites and available signals. Applications can also expose the fixed [StatLite Metrics v1 JSON profile](statlite-metrics-v1.md).

## Basic configuration

Create `statlite.yaml` in the directory where you run StatLite:

`server.listen`, `storage.sqlite_path`, and `polling.interval` are required.

```yaml
server:
  listen: "127.0.0.1:9090"

storage:
  sqlite_path: "./statlite.sqlite"

polling:
  interval: "30s"

targets:
  - name: "my-app"
    type: "spring"
    url: "https://example.com/actuator"
```

Run `statlite`, then open <http://127.0.0.1:9090>. This configuration monitors
one Spring Boot application, stores its history in a local SQLite database, and
polls it every 30 seconds.

If you already have a configuration, copy only the target entry into its
`targets` list. Run `statlite` from the directory containing `statlite.yaml`,
or select the file with `--config` as shown below.

The sections below explain target discovery, alternate configuration paths,
authentication, retention, polling, and other options.

StatLite loads `statlite.yaml` by default. Override with `--config`:

```bash
./statlite --config examples/actuator.yaml
# or, with an installed binary:
statlite --config /etc/statlite/config.yaml
```

See [`docs/integrations.md`](integrations.md) for the supported integration
matrix and first-class targets. For applications using StatLite Metrics v1,
see [Integrate an application with StatLite](integrate/) for framework guides
and examples. These integrations expose a `/statlite/metrics` endpoint;
configuration only tells StatLite where to poll it. See `examples/` for starter
templates (Actuator, Micronaut, StatLite Metrics, multi-target, self-monitoring)
and the Quarkus demo config
and `examples/spring-actuator-demo/` for a standalone Spring Boot demo app.

## Discover a target with `inspect`

Start with an application's base HTTP or HTTPS URL without a query string or
fragment:

```bash
statlite inspect 'http://localhost:8080'
```

Untyped inspection recognizes Spring, StatLite Metrics v1, and Quarkus at their
conventional paths. It also accepts a direct StatLite Metrics v1 URL. To inspect
a Quarkus application base URL or an exact Quarkus metrics URL, select the type:

```bash
statlite inspect --type quarkus 'http://localhost:9000'
statlite inspect --type quarkus 'http://localhost:9000/q/metrics'
```

See the [Quarkus target reference](targets/quarkus.md#target-inspection) for
bounded compatibility and exact/custom endpoint resolution.

Micronaut requires explicit typed inspection:

```bash
statlite inspect --type micronaut 'http://localhost:8080'
statlite inspect --type micronaut 'http://localhost:8080/prometheus'
statlite inspect --type micronaut 'http://localhost:8080/service'
```

See the [Micronaut target reference](targets/micronaut.md#target-inspection)
for endpoint resolution, compatibility, and inspection limits. Inspection
checks metrics and does not request health; configure authenticated targets
manually with the shared Basic Auth block.
Compatibility with the supported metrics contract does not prove Micronaut
framework identity.

For Traefik, inspect the exact metrics URL with the provider-qualified service label. Use the same value for `service` in YAML.

```bash
statlite inspect --type traefik --service alpha@file http://127.0.0.1:8082/metrics
```

FastAPI uses `type: fastapi` and the exact
`prometheus-fastapi-instrumentator` metrics URL:

```bash
statlite inspect --type fastapi 'http://localhost:8000/metrics'
```

Use the application metrics route directly, with the URL path matching the
exporter's `handler` label for the route. If a proxy rewrites that path,
exclude the internal metrics route in the exporter and choose an external
metrics URL path that does not match any application `handler` label.
StatLite filters the configured URL path from both request and duration
metrics, so a matching application handler would lose its traffic from
both. FastAPI polling supports Basic Auth through the shared configuration
block. Send an application request
before inspecting a cold endpoint to see its HTTP capabilities. See the
[FastAPI target guide](targets/fastapi.md) for the single-process and
two-worker shared registry recipes.

Django uses `type: django` and requires `django_metrics_mode: inline` or
`django_metrics_mode: separate`. Configure the exact django-prometheus
metrics URL. The `inline` mode filters the standard Django metrics view
from HTTP counts. The `separate` mode requires a metrics listener in the
application process and the Django metrics URL include removed. It can
also report average latency. See the [Django target guide](targets/django.md)
for setup and verified coverage.

```bash
statlite inspect --type django --django-metrics-mode inline 'http://localhost:8000/metrics'
statlite inspect --type django --django-metrics-mode separate 'http://localhost:8001/metrics'
```

Send an application request before inspecting a cold endpoint to see its HTTP
capabilities. Configure Basic Auth manually for polling protected endpoints.

Flask uses `type: flask` and the metrics URL exposed by the default
`PrometheusMetrics(app)` setup in one Flask process:

```bash
statlite inspect --type flask 'http://localhost:8000/metrics'
```

Send an application request before inspecting a cold endpoint to see its HTTP
capabilities. Configure Basic Auth manually for polling protected endpoints.
See the [Flask target guide](targets/flask.md) for setup and verified coverage.

Express uses `type: express` and the metrics URL from one application process
running `express-prom-bundle` with its default status-labelled histogram:

```bash
statlite inspect --type express 'http://localhost:3000/metrics'
```

Send an application request before inspecting a cold registry. For CPU, V8
heap and process start, enable the bundle's
`promClient: { collectDefaultMetrics: {} }` option. Configure Basic Auth
manually for polling protected endpoints. See the
[Express target guide](targets/express.md) for both recipes and verified coverage.

Fastify uses `type: fastify` and the direct metrics URL from one application
process running `fastify-metrics`:

```bash
statlite inspect --type fastify 'http://localhost:3000/metrics'
```

Use `routeMetrics: { registeredRoutesOnly: false }` to record unmatched URLs.
Set `endpoint: { url: '/metrics', config: { disableMetrics: true } }` to
exclude the scrape endpoint at source. Send an application request and a
request to an unmatched URL before inspecting. With no unmatched-route
observations, inspection reports partial compatibility and totals cover only
the instrumented traffic seen so far. Configure Basic Auth manually for
polling protected endpoints. See the [Fastify target guide](targets/fastify.md)
for setup, telemetry coverage, and the request tuple limit.

Laravel uses `type: laravel`, the exact Saimaz metrics URL, and a
required `prometheus_namespace` matching `PROMETHEUS_NAMESPACE`. Use APCu
in the serving FPM pool and keep the metrics route excluded. After sending
application traffic, run
`statlite inspect --type laravel --prometheus-namespace my_app http://localhost:8000/metrics`.
See the [Laravel target guide](targets/laravel.md) for complete YAML and setup.

Symfony uses `type: symfony`, the exact Artprima metrics URL and a
`prometheus_namespace` that matches the bundle configuration.

```yaml
targets:
  - name: symfony-app
    type: symfony
    url: http://localhost:8000/metrics
    prometheus_namespace: my_app
```

Use `statlite inspect --type symfony --prometheus-namespace my_app http://localhost:8000/metrics`
after sending application traffic. The supported Artprima profile uses
Symfony's YAML component and APCu enabled in the serving PHP pool. Register
the scrape route in Artprima's `ignored_routes`. StatLite selects the
`action="all"` response histogram and grouped response counters. The histogram
includes unmatched routes, Artprima excludes OPTIONS, and exact 404 counts
are unavailable. Configure Basic Auth manually for protected endpoints.
See the [Symfony target guide](targets/symfony.md) for setup and recovery.

Axum uses `type: axum` and the exact metrics URL from one application
process running the default axum-prometheus HTTP families.

```yaml
targets:
  - name: axum-app
    type: axum
    url: http://localhost:3000/metrics
```

Configure the exporter to ignore the scrape route, use matched route templates,
and label unmatched paths as `__unmatched__`. Send application traffic and
run `statlite inspect --type axum http://localhost:3000/metrics`. If a proxy
rewrites the scrape path, use an external path distinct from all instrumented
application endpoint labels. Configure Basic Auth manually for protected
endpoints. See the
[Axum target guide](targets/axum.md) for setup, coverage, and continuity limits.

Actix Web uses `type: actix` with the exact actix-web-prom metrics URL and
the fixed `actix` namespace. Use one registry shared across workers, exclude
the scrape route, and mask unmatched paths as `__unmatched__`. After sending
application traffic, run `statlite inspect --type actix http://localhost:3000/metrics`.
See the [Actix Web target guide](targets/actix.md) for setup and limits. Both
Rust target types automatically collect optional process CPU and uptime when
their exporter exposes the supported Linux process metrics.

On success, plain `inspect` prints the recognized capabilities, a minimal
configuration, and commands to create or add it. The suggested target gets a
stable `<type>-<host>-<port>` name. Override it with `--name` if needed;
target names identify stored history, so keep the name stable.

To write a new config or add the detected target to an existing one:

```bash
statlite inspect 'http://localhost:8080' --create-config ./statlite.yaml
statlite inspect 'http://localhost:8080' --add-to-config ./statlite.yaml
statlite inspect 'http://localhost:9000' --type quarkus --name orders --add-to-config /etc/statlite/statlite.yaml
```

The options also work before the URL. Both write modes require an explicit
destination path and one confidently detected target. `--create-config PATH`
refuses an existing path and does not create parent directories. The relative
`storage.sqlite_path` in a newly created config resolves from the config file's
directory. `--add-to-config PATH` requires an existing file with `targets:` as
its last top-level section and a normal list. Target names must be unique.
Targets of the same type can share an endpoint when their Traefik services
differ or when their Laravel or Symfony `prometheus_namespace` values differ.
All other appends require a distinct endpoint URL. A YAML `...` document
terminator also prevents automatic append. If an existing target's name,
endpoint, service, or namespace uses an environment variable, add the new
target manually because `inspect` cannot safely check for conflicts. For other layouts, copy the suggested entry manually. Restart
StatLite after adding a target so it reads the updated config.

`--add-to-config` updates the file in place and does not provide atomic
replacement semantics. For production configuration changes, edit a copy and
deploy it using your normal replacement procedure.

> [!IMPORTANT]
> Quote URLs containing `?` or `&`. Untyped inspection does not accept a query
> string. Plain inspection is bounded and read-only: it does not load
> configuration, create state, start monitoring, or accept authentication
> options. Invalid, unreachable, unrecognized, or ambiguous targets fail without
> printing configuration or changing a config file.

## Server

```yaml
server:
  listen: "127.0.0.1:9090"
```

Keep `listen` on loopback for local access. For remote access, use a VPN, SSH
tunnel, or authenticating reverse proxy. Inside a container, listening on a
non-loopback address is normal; restrict the published host port. See
[Security and Remote Access](security.md) for the access model and examples.

## Storage

```yaml
storage:
  sqlite_path: "./statlite.sqlite"
  # Default is 90 days when omitted; set to 0 for unlimited retention.
  retention_days: 90
```

`sqlite_path` must be writable by the StatLite process.
See [StatLite disk space requirements](disk-usage.md) for database size
estimates and filesystem headroom.

Relative `sqlite_path` values resolve from the directory in the config path
supplied to StatLite, independent of the directory where StatLite is started.
If that config path is a symbolic link, its directory is used rather than the
directory containing the link target. Absolute paths, including
environment-expanded absolute paths, are used as written. This differs from
releases before v0.4.3, which resolved relative paths from the process working
directory. During the compatibility window,
StatLite warns and continues with the new path when it finds history only at
the previous working-directory-relative location; it does not automatically
open or move the old database file.

Runtime SQLite files (`*.sqlite`, `*.sqlite-shm`, `*.sqlite-wal`) should not be
committed.

### Retention

StatLite keeps SQLite history for **90 days** by default. On startup, and then every 24 hours while running, it deletes poll snapshots older than the configured retention window; related metric samples and collector events are removed automatically.

Set `retention_days: 0` to disable cleanup and keep history indefinitely. Existing SQLite files are pruned on the first startup after retention is enabled unless retention is set to `0`.

## Polling

```yaml
polling:
  interval: "30s"
  timeout: "10s"
```

* `interval`: how often each target is polled (positive Go duration, required).
* `timeout`: per-poll HTTP timeout (positive Go duration; default `10s` if omitted).

Use `30s` or longer for production deployments. Shorter intervals increase
HTTP requests, SQLite writes, and database growth, and are best reserved for
explicitly labeled local demos.

Each target is polled immediately on startup. If that first poll succeeds and
needs a new counter baseline because the target has no stored history or starts
a new application run, StatLite makes one follow-up poll after three seconds,
or after the configured interval when it is shorter. Gauge-only targets and
targets with a compatible stored baseline use the configured interval normally.

## Targets

At least one target is required. Names must be unique. Multiple Laravel
targets can poll the same endpoint with different `prometheus_namespace`
values. The same rule applies to multiple Symfony targets.

Target URLs must use `http://` or `https://`, include a host, and omit
fragments and embedded credentials. For exporter-specific URL requirements and complete target YAML, see [Traefik](targets/traefik.md), [FastAPI](targets/fastapi.md), [Django](targets/django.md), [Flask](targets/flask.md), [Express](targets/express.md), [Fastify](targets/fastify.md), and [Hono](targets/hono.md).

### Caddy HTTP metrics

```yaml
targets:
  - name: app-via-caddy
    type: caddy
    url: http://127.0.0.1:2019/metrics
    host: app.example.com
```

`url` is the exact metrics endpoint and `host` is required, matching the Caddy
host label exactly. See the [Caddy onboarding guide](targets/caddy.md) for
`per_host`, HTTPS setup, private Docker endpoints, diagnostics, and limitations.
Optional Basic Auth is supported; health and host-resource options are not.
Caddy targets require manual configuration.

### Spring Boot Actuator

```yaml
targets:
  - name: "my-app"
    type: "spring"
    url: "https://example.com/actuator"
    metrics_source: "auto"
    auth:
      type: "basic"
      username: "admin"
      password: "change-me"
```

`url` is the Spring management base URL. StatLite derives the health and
metrics endpoints from it. `type` may be omitted for compatibility with older
Spring configurations, but new configuration should use explicit
`type: "spring"`.

`metrics_source` accepts `auto`, `prometheus`, or `actuator` and defaults to
`auto` when omitted. `auto` prefers a compatible Spring Prometheus endpoint and
falls back to Actuator metrics only when the endpoint is absent or returns a
valid but incompatible exposition. Authentication, transient, malformed, and
resource-limit failures are retried without changing sources. Once selected,
the source remains fixed until the target collector is recreated. Health is
collected independently from the Actuator health endpoint. If health retrieval
fails but at least one independently usable metric sample is collected, the
poll remains successful, health stays unavailable, and StatLite records a
focused warning. If no usable metric sample is collected, the poll fails even
when health responded.

`actuator_base_url` is deprecated; use `url`. See
[Deprecations and compatibility](deprecations.md#actuator_base_url) for its
temporary compatibility behavior.

Missing optional metrics are handled gracefully: values may appear as `null` or charts may show gaps instead of failing the whole poll.

Host metrics are disabled for Spring targets by default. In the common
single-host setup, monitor host CPU, memory, and disk through the
`statlite-self` target instead. For a remote Spring Boot application where
running StatLite on that host is undesirable, enable Actuator host collection
for that target:

```yaml
targets:
  - name: "remote-app"
    type: "spring"
    url: "https://remote.example.com/actuator"
    collect_host_metrics: true
```

This adds polls for `system.cpu.usage`, `disk.free`, and `disk.total`. The
resulting CPU and disk values describe the execution environment visible to
the Spring Boot process, which may be a container rather than the physical
host.

See the [Spring target reference](targets/spring.md) for source selection,
health, remote host metrics, and the Spring demo.

### Quarkus Micrometer metrics

```yaml
targets:
  - name: "orders"
    type: "quarkus"
    url: "http://localhost:9000/q/metrics"
```

`url` is the exact metrics endpoint, normally `/q/metrics`. Optional SmallRye
Health is collected independently; unavailable health does not discard valid
metrics or synthesize stored application health. Successful metrics collection
without explicit health can display `UP` with a collection-based dashboard hint.

See the [Quarkus target reference](targets/quarkus.md) for health derivation and
overrides, compatibility, normalized metrics, and the tested setup.

### Micronaut Micrometer metrics

```yaml
targets:
  - name: "orders"
    type: "micronaut"
    url: "http://localhost:8080/prometheus"
```

Use explicit `type: "micronaut"`; omitted `type` still defaults to Spring.
`url` is the exact metrics endpoint, normally `/prometheus`. The application
requires management and Micrometer configuration.

See the [Micronaut target reference](targets/micronaut.md) for application
setup, tested versions, metric mapping, and optional management/JDBC health.

### Basic Auth

```yaml
auth:
  type: "basic"
  username: "${STATLITE_ACTUATOR_USERNAME}"
  password: "${STATLITE_ACTUATOR_PASSWORD}"
```

Only `basic` is supported. The same `auth` block applies to Quarkus and
Micronaut metrics and health endpoints as well as Spring endpoints. Prefer
environment variables for credentials, so they are not stored in plaintext YAML. Export them before
starting StatLite (or set them with your service manager):

```bash
export STATLITE_ACTUATOR_USERNAME="admin"
export STATLITE_ACTUATOR_PASSWORD="replace-with-a-secret"
statlite --config /etc/statlite/config.yaml
```

StatLite expands environment variables across the entire YAML file once at startup, before it parses the config. Both `$VAR` and `${VAR}` work; unset variables expand to an empty string. Shell-style defaults such as `${VAR:-default}` are not supported. Use `$${` for a literal `${` in the config. Restart StatLite after changing an environment variable.

Plaintext credentials still work as a fallback. Restrict config file permissions when they are present:

```bash
chmod 600 /etc/statlite/config.yaml
chown statlite:statlite /etc/statlite/config.yaml
```

StatLite strips credentials from source endpoints before showing them in the dashboard or API responses.

### StatLite Metrics v1

```yaml
targets:
  - name: "python-demo"
    type: "statlite-metrics"
    url: "http://127.0.0.1:8000/statlite/metrics"
```

Applications using `type: statlite-metrics` expose the fixed
`statlite-metrics/v1` JSON profile. See [StatLite Metrics v1](statlite-metrics-v1.md)
for the complete response format, field semantics, and implementation guidance.
StatLite performs one bounded JSON GET per poll; Basic Auth is not part of v1.

### StatLite self-monitoring

Self-monitoring lets StatLite monitor its own application, process, and local
resources by polling its `/statlite/metrics` endpoint. The `statlite-self` target
reports CPU, memory, and filesystem resources visible to the StatLite process,
including the filesystem containing its SQLite database. Local host metrics are
unavailable on Windows; see [limitations](windows.md#available-metrics-and-limits).

![StatLite host monitoring dashboard](images/host-monitoring.webp)

Save this configuration to `statlite.yaml`:

```yaml
server:
  listen: "127.0.0.1:9090"

storage:
  sqlite_path: "./statlite-self.sqlite"

polling:
  interval: "30s"

targets:
  - name: "statlite-self"
    type: "statlite-metrics"
    url: "http://127.0.0.1:9090/statlite/metrics"
```

Then run:

```bash
statlite
```

Open <http://127.0.0.1:9090> to see the `statlite-self` target.

To use a different port, change both `server.listen` and the target `url`.
To add self-monitoring to an existing configuration, copy only the target entry
into its `targets` list and match the URL to that instance's listening address.

`type: "statlite-metrics"` polls the fixed `statlite-metrics/v1` JSON profile.
To monitor another StatLite instance, set the target URL to that instance's
`/statlite/metrics` endpoint.

For a remote application, a central StatLite instance cannot obtain that
machine's host resources unless the application emits the optional host fields
in `statlite-metrics/v1` or another StatLite instance runs on the remote host.

## Dashboard URL state

Selected target and time range are stored in the query string, so you can bookmark a view:

```text
/?target=catalog-api&range=1h
```

## API notes

* The read-only `/api/v1/status`, `/api/v1/events`, and `/api/v1/metrics`
  endpoints are the supported external automation API. See the [External API
  reference](api.md) for fields, bounds, examples, and access assumptions.
  Other dashboard `/api/*` routes are internal and are not a compatibility
  contract.
* `/healthz` exposes process version and storage readiness. Monitored-target
  poll failures do not mark the process unhealthy; SQLite failure does
  (`status: "error"`, HTTP 503). Use `/api/v1/status` for target collection and
  reported application/dependency health.

## Example files

| File | Purpose |
|------|---------|
| `statlite.yaml` (repo root) | Default Quick Start that monitors StatLite itself |
| `examples/actuator.yaml` | Single Spring Boot Actuator target with Basic Auth placeholders |
| `examples/micronaut.yaml` | Exact Micronaut Prometheus endpoint with optional management health |
| `examples/statlite.yaml` | Monitor another StatLite instance with `statlite-metrics` |
| `examples/multi-target.yaml` | Illustrative multi-target mix (Actuator + StatLite Metrics + self) |
| `examples/quarkus-metrics-demo/` | Pinned Quarkus Micrometer metrics fixture and traffic recipe |
| `examples/spring-actuator-demo/` | Standalone Spring Boot demo app that emits Actuator and Micrometer metrics |

## Systemd

A starter unit is in [statlite.service.example](statlite.service.example). Point `ExecStart` at your binary and config path. Installers do not install this unit automatically.

## View existing history without polling

`--no-poll` is a troubleshooting convenience for inspecting existing SQLite
history in the dashboard, not a separate supported operating mode; behavior
of other interfaces in this mode is not part of the supported contract.

Use `--no-poll` with a normal YAML configuration to serve the dashboard from
existing SQLite history without contacting any configured target:

```bash
statlite --config /etc/statlite/config.yaml --no-poll
```

This mode disables startup, periodic, and manual debug polling. It also skips
retention cleanup, shows stored history outside the configured retention
window, and freezes dashboard time ranges at the newest stored poll. When the
database has no polls, the dashboard uses the current time instead.

For troubleshooting chart optimizations, the CLI-only `--raw-series` flag
bypasses dashboard sampling and aggregation, returning the full-resolution series
within the effective requested range. Normal retention clamping applies while
polling is enabled. It can be combined with `--no-poll`; counter/restart semantics
still apply, but long ranges require more server and browser work.

## Attention

Attention automatically detects elevated HTTP 5xx error rates for supported
targets. It is enabled by default and requires no additional configuration.

You can change the shared thresholds or disable Attention globally.
See [Attention](attention.md) for details and configuration examples.
