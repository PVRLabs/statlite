# Supported integrations

Spring Boot Actuator is StatLite’s reference integration for application metrics
and health. Native coverage also includes selected Java,
Python and Node.js frameworks and HTTP reverse proxies. Each target guide
describes its tested setup and available signals.
Prometheus and OpenMetrics are wire formats used by some adapters; StatLite is
not a generic Prometheus scraper or metrics database.

Integrations map into StatLite's curated [metric vocabulary](metrics.md) and omit
incompatible measurements. See the
[product boundary](product.md#metric-vocabulary).

## Support matrix

| Integration | Status | Metrics source(s) | Endpoint or configuration | Notes |
| --- | --- | --- | --- | --- |
| Spring Boot 3.5.x | Supported | Actuator JSON; Micrometer Prometheus/OpenMetrics | Spring Boot Actuator | Both sources are collected through the `spring` target. |
| Spring Boot 4.0.x | Supported | Actuator JSON; Micrometer Prometheus/OpenMetrics | Spring Boot Actuator | Both sources are collected through the `spring` target. |
| Spring Boot Actuator | Supported | Actuator JSON | `/actuator` management base URL | Actuator health is the normal Spring health source; application request, JVM, process, and optional host concepts are normalized into StatLite's fixed vocabulary. |
| Spring Micrometer Prometheus | Supported | Prometheus/OpenMetrics exposition | Configured Prometheus endpoint | This is a Spring source option, not a generic `prometheus` target. |
| Quarkus 3.39.x | Supported | Micrometer Prometheus/OpenMetrics exposition; optional SmallRye Health | Conventional `/q/metrics`; optional `/q/health` | Explicit `quarkus` target; datasource health is normalized when published. |
| [Micronaut 5.2.11 (tested setup)](targets/micronaut.md#tested-versions) | Supported | Micrometer 1.17.1 Prometheus exposition; optional management health | Exact `/prometheus`; optional `/health` | Public CI and private certification; explicit `micronaut` target; JDBC health requires visible aggregate details. |
| [Caddy 2.11.4](targets/caddy.md) | Supported | Built-in per-host HTTP duration counters | Exact metrics URL plus required host | Named HTTPS site with one direct reverse proxy or direct static file serving. HTTP charts only. |
| [Traefik 3.8.0](targets/traefik.md) | Supported | Built-in service metrics | Exact URL and service label | Proxy HTTP traffic and latency. Backend health and resources are unavailable. |
| [FastAPI 0.121.3](targets/fastapi.md) | Supported | prometheus-fastapi-instrumentator | Direct metrics URL | Exact 404 requires exact statuses. The certified two-worker aggregate exposes HTTP signals only. |
| [Django 5.2.8](targets/django.md) | Supported | django-prometheus | Exact URL and inline or separate mode | Single process. Average latency requires the separate listener. |
| [Flask 3.1.2](targets/flask.md) | Supported | prometheus-flask-exporter | Exact metrics URL | Single process. Path histogram overflow leaves HTTP counts available. |
| [Express 5.1.0](targets/express.md) | Supported | express-prom-bundle | Exact metrics URL | Single process. Middleware order sets coverage. Optional process metrics include V8 heap. |
| [Fastify 5.6.2](targets/fastify.md) | Supported | fastify-metrics 12.1.0 | Direct metrics URL | Single process. Enable unmatched-route tracking for full 404 coverage. Use the direct scrape URL. |
| [NestJS 11.1.11](integrate/node/nestjs.md) | Supported | express-prom-bundle or fastify-metrics | Direct `/metrics` URL | One Node.js process using the Express or Fastify adapter and its existing target type. |
| [Hono 4.13.23](targets/hono.md) | Supported | @hono/prometheus 1.0.3 | Direct metrics URL | Single Node.js process with @hono/node-server. Register the scrape route before the metrics middleware. |
| StatLite Metrics v1 | Supported | Fixed `statlite-metrics/v1` response | `/statlite/metrics` | Fixed producer contract for StatLite and compatible applications. See the [direct integration guides](integrate/). |

For these six exporters, UP indicates successful collection. Application and database health are unavailable. The Python targets omit heap, and the FastAPI multiprocess recipe also omits CPU and process identity.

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

## Spring Boot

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

## Quarkus

Quarkus is a first-class `type: quarkus` target with an exact metrics endpoint,
normally `/q/metrics`, and optional SmallRye Health. Support covers StatLite's
bounded Quarkus/Micrometer contract, including datasource health when published.
See the [Quarkus target reference](targets/quarkus.md) for normalized concepts,
compatibility, health behavior, custom endpoints, inspection, and the pinned
Quarkus 3.39.1 / Java 21 fixture.

## Micronaut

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

## Caddy

Use [Caddy HTTP monitoring](targets/caddy.md) for one exact host on a named
HTTPS site with one direct reverse proxy or direct static file serving.
Caddy observes requests, errors, and average response time for that host.
Collection UP indicates that StatLite can collect the metrics. The guide
covers loopback admin and private Docker read-only endpoint setups.

## Rust

| Framework | Available recipe | Native Prometheus target |
| --- | --- | --- |
| Axum | [Metrics v1](integrate/rust/axum.md) | Planned |
| Actix Web | [Metrics v1](integrate/rust/actix-web.md) | Planned |

Start with Metrics v1 for StatLite-only Rust deployments. Both recipes use
`type: statlite-metrics` and provide aggregate HTTP metrics, application-owned
status, and process restart identity. On Linux they also report process CPU
and RSS.

## Scope boundaries

Start with the native target for a supported framework. StatLite polls its exporter directly without a Prometheus server or StatLite SDK. StatLite Metrics v1 offers lightweight application-owned instrumentation, explicit health reporting and control over collection. See the [Metrics v1 guides](integrate/).
The [AdonisJS](integrate/node/adonisjs.md), [Javalin](integrate/java/javalin.md),
[TanStack Start](integrate/node/tanstack-start.md), and [Vue/Nuxt](integrate/node/vue-nuxt.md) recipes use application-owned
Metrics v1 endpoints and are outside integration CI.

StatLite does not currently provide a generic Prometheus target, arbitrary
metric storage, Prometheus querying, remote write, or a Prometheus-compatible
time-series database. Supported integrations expose only the normalized
concepts that StatLite can use for its dashboard, health, and diagnostics.

Framework adapters omit
health when their certified integration contract has no explicit authoritative
health signal. Metrics collection alone establishes reporting availability.
