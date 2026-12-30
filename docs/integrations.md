# Supported integrations

Spring Boot Actuator is StatLite’s reference integration for application metrics
and health. Native coverage also includes selected Java,
Python, Node.js, PHP, and Rust frameworks and HTTP reverse proxies. Application-owned
Metrics v1 recipes extend coverage to other stacks. Each guide describes its
tested setup and available signals.

Integrations map into StatLite's curated [metric vocabulary](metrics.md) and omit
incompatible measurements. See the
[product boundary](product.md#metric-vocabulary).

## Support matrix

| Integration | Status | Metrics source(s) | Endpoint or configuration | Notes |
| --- | --- | --- | --- | --- |
| Spring Boot 3.5.x | Supported | Actuator JSON; Micrometer Prometheus/OpenMetrics | Spring Boot Actuator | Both sources are collected through the `spring` target. |
| Spring Boot 4.0.x | Supported | Actuator JSON; Micrometer Prometheus/OpenMetrics | Spring Boot Actuator | Both sources are collected through the `spring` target. |
| Spring Boot Actuator | Supported | Actuator JSON | `/actuator` management base URL | Actuator provides health, request, JVM, process, and optional host metrics. Spring Boot 2.7.18 was [smoke-tested](quickstart-spring.md#monitor-an-existing-spring-boot-27-app) with Actuator JSON. |
| Spring Micrometer Prometheus | Supported | Prometheus/OpenMetrics exposition | Configured Prometheus endpoint | This is a Spring source option, not a generic `prometheus` target. |
| Quarkus 3.39.x | Supported | Micrometer Prometheus/OpenMetrics exposition; optional SmallRye Health | Conventional `/q/metrics`; optional `/q/health` | Explicit `quarkus` target; datasource health is normalized when published. |
| [Micronaut 5.2.11 (tested setup)](targets/micronaut.md#tested-versions) | Supported | Micrometer 1.17.1 Prometheus exposition; optional management health | Exact `/prometheus`; optional `/health` | Public CI and private certification; explicit `micronaut` target; JDBC health requires visible aggregate details. |
| [FastAPI 0.121.3](targets/fastapi.md) | Supported | prometheus-fastapi-instrumentator 7.1.0 | Direct metrics URL | Exact 404 requires exact statuses. The verified two-worker Uvicorn shared registry exposes HTTP signals only. |
| [Django 5.2.8](targets/django.md) | Supported | django-prometheus 2.4.1 | Exact URL and inline or separate mode | Single process or verified two-worker Gunicorn shared registry. Average latency requires the separate listener. |
| [Flask 3.1.2](targets/flask.md) | Supported | prometheus-flask-exporter 0.23.2 | Exact metrics URL | Single process or verified two-worker Gunicorn shared registry. Path histogram overflow leaves HTTP counts available. |
| [Express 5.1.0](targets/express.md) | Supported | express-prom-bundle 8.0.0 | Exact metrics URL | Single process. Middleware order sets coverage. Optional process metrics include V8 heap. |
| [Fastify 5.6.2](targets/fastify.md) | Supported | fastify-metrics 12.1.0 | Direct metrics URL | Single process. Enable unmatched-route tracking for full 404 coverage. Use the direct scrape URL. |
| [Hono 4.13.23](targets/hono.md) | Supported | @hono/prometheus 1.0.3 | Direct metrics URL | Single Node.js process with @hono/node-server. Register the scrape route before the metrics middleware. |
| [NestJS 11.1.11](integrate/node/nestjs.md) | Supported | express-prom-bundle or fastify-metrics | Direct `/metrics` URL | One Node.js process using the Express or Fastify adapter and its existing target type. |
| [Laravel 13.45.0](targets/laravel.md) | Supported | Saimaz 2.3.0 with APCu | Exact metrics URL and namespace | One FPM master. HTTP counts, exact 404, grouped errors, and average latency. |
| [Symfony 7.4](targets/symfony.md) | Supported | Artprima 1.22.1 with APCu | Exact metrics URL and namespace | One FPM master. Grouped errors and average latency. |
| [Axum 0.8.9](targets/axum.md) | Supported | axum-prometheus 0.10.1 | Exact metrics URL | Single process with bounded route labels. Optional Linux process metrics. |
| [Actix Web 4.13.0](targets/actix.md) | Supported | actix-web-prom 0.10.0 | Exact metrics URL, fixed `actix` namespace | One process and one registry across workers. Optional Linux process metrics. |
| [Caddy 2.11.4](targets/caddy.md) | Supported | Built-in per-host HTTP duration counters | Exact metrics URL plus required host | Named HTTPS site with one direct reverse proxy or direct static file serving. HTTP charts only. |
| [Traefik 3.8.0](targets/traefik.md) | Supported | Built-in service metrics | Exact URL and service label | Proxy HTTP traffic and latency. Backend health and resources are unavailable. |
| StatLite Metrics v1 | Supported | Fixed `statlite-metrics/v1` response | `/statlite/metrics` | Fixed producer contract for StatLite and compatible applications. See the [direct integration guides](integrate/). |

For the native Python and Node.js exporter setups, UP indicates successful
collection. Application and database health are unavailable. The native Python
targets omit heap, and their shared-registry setups also omit CPU and process
restart identity.

Support means that the integration has an owned endpoint and source contract,
bounded collection behavior, normalization rules, and regression or
certification evidence that can be verified through recognized signals,
inspection, fixtures, or tests. A framework can appear here as “In development”
without being accepted as a production target yet. Where an ecosystem has no
stable framework-owned contract, support may be limited to one explicitly
documented and tested library/configuration/metric setup. That certification
covers only the named setup and contract, not arbitrary metrics emitted by the
language or framework. Supporting a source format means only that the named
adapter understands that source's documented contract; it does not enable
arbitrary metric ingestion.

See [Public integration testing](integration-testing.md) for how the shipped
examples are exercised in the shared public workflow.

## Java

### Spring Boot

Configure Spring applications with `type: spring` or omit `type` for the
default. The `url` is the Actuator management base URL. Spring can use its
Actuator source, its Micrometer Prometheus source, or
[automatic source selection](targets/spring.md#metrics-source-and-health). Health is an
independent authoritative Actuator signal. If its retrieval fails, StatLite
leaves health unavailable, retains independently usable metrics, and records a
focused warning. A poll still requires at least one usable metric sample to
count as reporting.

See the [Spring target reference](targets/spring.md) for configuration,
source selection, health, and remote host metrics.
For the verified Spring Boot 2.7.18 setup, see the
[Spring quickstart](quickstart-spring.md#monitor-an-existing-spring-boot-27-app).

### Quarkus

Quarkus is a first-class `type: quarkus` target with an exact metrics endpoint,
normally `/q/metrics`, and optional SmallRye Health. Support covers StatLite's
bounded Quarkus/Micrometer contract, including datasource health when published.
See the [Quarkus target reference](targets/quarkus.md) for normalized concepts,
compatibility, health behavior, custom endpoints, inspection, and the pinned
Quarkus 3.39.1 / Java 21 fixture.

### Micronaut

Micronaut is a first-class explicit `type: micronaut` target with an exact
metrics endpoint, normally `/prometheus`, and optional management health.
Certification covers the Micronaut 5.2.11 setup and its documented metrics and
health contract. Quarkus and Micronaut retain separate label and health
contracts. See the [Micronaut target reference](targets/micronaut.md) for
application setup, tested versions, normalization, JDBC health visibility,
custom endpoints, and typed inspection.

Spring Boot, Quarkus, and Micronaut memory is JVM heap used. It is runtime-managed
application memory, not process RSS, container memory, or a configured maximum
heap size.

### Javalin

The application-owned Javalin recipe uses Javalin Micrometer and exposes
`/statlite/metrics` for the `statlite-metrics` target. The pinned example uses
Javalin 7.2.3 and runs outside integration CI. See the [Javalin recipe](integrate/java/javalin.md).

## JavaScript / TypeScript (Node.js)

| Framework | Integration | Target type |
| --- | --- | --- |
| Express | [Native](targets/express.md) or [Metrics v1 recipe](integrate/node/express.md) | `express` or `statlite-metrics` |
| Fastify | [Native](targets/fastify.md) | `fastify` |
| Hono | [Native](targets/hono.md) | `hono` |
| NestJS | [Via native Express or Fastify adapters](integrate/node/nestjs.md) | `express` or `fastify` |
| Next.js App Router | [Metrics v1 recipe](integrate/node/nextjs.md) or [Caddy](targets/caddy.md) / [Traefik](targets/traefik.md) | `statlite-metrics`, `caddy`, or `traefik` |
| AdonisJS | [Metrics v1 recipe](integrate/node/adonisjs.md) | `statlite-metrics` |
| Vue / Nuxt | [Metrics v1 recipe](integrate/node/vue-nuxt.md) | `statlite-metrics` |
| TanStack Start | [Metrics v1 recipe](integrate/node/tanstack-start.md) | `statlite-metrics` |
| SvelteKit | [Metrics v1 recipe](integrate/node/sveltekit.md) | `statlite-metrics` |

Native targets read the documented Prometheus exporters directly. Metrics v1
recipes add an application-owned JSON endpoint. The AdonisJS, Vue / Nuxt,
TanStack Start, SvelteKit, and Next.js recipes are outside integration CI.

The guides cover one Node.js server process per target. Hono uses
`@hono/node-server`, and Nuxt and TanStack Start use persistent Nitro
`node-server` builds. SvelteKit uses `@sveltejs/adapter-node`. Coverage is
server-side. Bun, Deno, edge runtimes,
browser-side monitoring, and clustered Node.js deployments are outside these
documented setups.

## Python

| Framework | Integration | Target type |
| --- | --- | --- |
| FastAPI | [Native](targets/fastapi.md) or [Metrics v1 recipe](integrate/python/fastapi.md) | `fastapi` or `statlite-metrics` |
| Django | [Native](targets/django.md) or [Metrics v1 recipe](integrate/python/django.md) | `django` or `statlite-metrics` |
| Bottle | [Metrics v1 recipe](integrate/python/bottle.md) | `statlite-metrics` |
| Flask | [Native](targets/flask.md) | `flask` |

The native guides cover single-process setups and verified two-worker
configurations on one host. FastAPI uses [two Uvicorn workers](targets/fastapi.md#two-uvicorn-workers-with-a-shared-registry).
Django and Flask use Gunicorn 23.0.0 with two `gthread` workers and two threads
per worker on Linux. See the worker setup guides for
[Django](targets/django.md#two-gunicorn-workers-with-a-shared-registry) and
[Flask](targets/flask.md#two-gunicorn-workers-with-a-shared-registry).

The worker configurations aggregate HTTP counts and errors using a shared
`PROMETHEUS_MULTIPROC_DIR` dedicated to one deployment. Keep it across worker
replacements and use a fresh directory for each full deployment start. Average
response time requires matching duration and request counts. Django also
requires a separate metrics listener for latency. CPU, heap, and process restart
identity are unavailable, so a full restart can go undetected if counters catch
up between polls. The FastAPI and Django Metrics v1 recipes use single-process
instrumentation.

## Rust

| Framework | Available recipe | Native Prometheus target |
| --- | --- | --- |
| Axum | [Metrics v1](integrate/rust/axum.md) | [Axum](targets/axum.md) |
| Actix Web | [Metrics v1](integrate/rust/actix-web.md) | [Actix Web](targets/actix.md) |

Start with Metrics v1 for StatLite-only Rust deployments. Both recipes use
`type: statlite-metrics` and provide aggregate HTTP metrics, application-owned
status, and process restart identity. On Linux they also report process CPU
and RSS.

## Go

| Framework | Integration | Target type |
| --- | --- | --- |
| Go `net/http` | [Metrics v1 recipe](integrate/go/net-http.md) | `statlite-metrics` |
| Gin | [Metrics v1 recipe](integrate/go/gin.md) | `statlite-metrics` |

Both Go recipes expose an application-owned `/statlite/metrics` endpoint.
They report aggregate HTTP traffic, errors and average latency, application
status, allocated Go heap, estimated CPU, and restart identity. Point each
target at one stable application process. Both demos run in
[public integration testing](integration-testing.md).

## Reverse proxies

### Caddy

Use [Caddy HTTP monitoring](targets/caddy.md) for one exact host on a named
HTTPS site with one direct reverse proxy or direct static file serving.
Caddy observes requests, errors, and average response time for that host.
Collection UP indicates that StatLite can collect the metrics. The guide
covers loopback admin and private Docker read-only endpoint setups.

### Traefik

The `traefik` target reads Traefik's built-in Prometheus exporter directly,
without a separate Prometheus server. Each target monitors one HTTP service
using its exact `service` label, including the provider suffix. Multiple
targets can share a metrics endpoint with distinct service selectors.

StatLite reports request counts, HTTP errors, and average response time for
the selected service. UP indicates that StatLite can collect service metrics.
Backend application health requires a direct application integration. See the
[Traefik target guide](targets/traefik.md).

## StatLite Metrics v1

An application serves a fixed `statlite-metrics/v1` JSON snapshot, usually at
`/statlite/metrics`, for the `statlite-metrics` target. The contract requires an
explicit application status and defines optional HTTP, process, and host
metrics and database status. The application controls what it instruments
and how it computes its health status.

Start with the native target when its documented exporter covers your needs.
StatLite polls the native endpoint directly without a separate Prometheus
server or StatLite SDK. Choose Metrics v1 when a native target is unavailable or you
want to own the instrumentation and report application health explicitly.
See the [Metrics v1 specification](statlite-metrics-v1.md) and the
[application integration recipes](integrate/).

## Scope boundaries

StatLite does not currently provide a generic Prometheus target, arbitrary
metric storage, Prometheus querying, remote write, or a Prometheus-compatible
time-series database. Supported integrations expose only the normalized
concepts that StatLite can use for its dashboard, health, and diagnostics.

Framework adapters omit
health when their certified integration contract has no explicit authoritative
health signal. Metrics collection alone establishes reporting availability.
