# Integrate an application with StatLite

Use this page to choose an application integration and find a copyable guide.
These guides are for small and self-hosted applications that need traffic,
errors, latency, application status, and basic process signals without
operating a Prometheus server and Grafana stack.

## Choose an integration path

Start with the native target for a supported framework. StatLite polls its exporter directly without a Prometheus server or StatLite SDK. Choose StatLite Metrics v1 for lightweight, application-owned instrumentation with fixed metrics, explicit health reporting and control over collection.

Find exporter setup and target YAML in the [native support matrix](../integrations.md). For v1, choose a guide below to expose the application-owned JSON endpoint.

For StatLite-only Rust deployments, start with Metrics v1. StatLite v0.10.0
adds native Prometheus targets for [Axum](../targets/axum.md) and
[Actix Web](../targets/actix.md).

For NestJS, use the [native Express or Fastify recipe](node/nestjs.md).

## Framework guides

| Framework | Guide | Runnable example |
| --- | --- | --- |
| FastAPI | [FastAPI](python/fastapi.md) | [FastAPI demo](../../examples/python-fastapi-demo/) |
| Express | [Express](node/express.md) | [Express demo](../../examples/node-express-demo/) |
| Next.js App Router | [Next.js](node/nextjs.md) | [Next.js demo](../../examples/nextjs-demo/) |
| AdonisJS | [AdonisJS](node/adonisjs.md) | [AdonisJS demo](../../examples/adonisjs-demo/) |
| TanStack Start | [TanStack Start](node/tanstack-start.md) | [TanStack Start demo](../../examples/tanstack-start-demo/) |
| Vue/Nuxt | [Vue/Nuxt](node/vue-nuxt.md) | [Vue/Nuxt demo](../../examples/vue-nuxt-demo/) |
| SvelteKit | [SvelteKit](node/sveltekit.md) | [SvelteKit demo](../../examples/sveltekit-demo/) |
| Bottle | [Bottle](python/bottle.md) | [Bottle demo](../../examples/python-bottle-demo/) |
| Django | [Django](python/django.md) | [Django demo](../../examples/python-django-demo/) |
| Go `net/http` | [Go `net/http`](go/net-http.md) | [Go net/http demo](../../examples/go-net-http-demo/) |
| Gin | [Gin](go/gin.md) | [Go Gin demo](../../examples/go-gin-demo/) |
| Axum | [Axum](rust/axum.md) | [Rust demo](../../examples/rust-metrics-demo/) |
| Actix Web | [Actix Web](rust/actix-web.md) | [Rust demo](../../examples/rust-metrics-demo/) |

See the [Java integration guide](java/README.md) for application-owned Metrics
v1, including the Javalin Micrometer recipe and CoilBase monitoring.

These guides use `type: statlite-metrics`. The stable guide locations are suitable for linking
from configuration tools. Most examples use the conventional
`/statlite/metrics` endpoint. Follow the guide for the path and application setup.

## What the direct helpers add

The guides above show the complete helper and application registration. The
linked demos include runnable source and verification steps. You copy the
helper into your own source tree and can inspect, modify, test, and review it with your usual tools.
The helpers use the application's framework and runtime APIs without a
StatLite SDK or exporter library. The Rust recipes use `serde_json` and `time`
for JSON and RFC 3339 formatting. FastAPI and Go `net/http` helpers use only
their respective standard libraries.

These helpers make no outbound network requests, send no telemetry to PVR Labs
or another external service, and perform no database I/O during snapshot
collection. Your own StatLite instance pulls JSON from the application endpoint.
The response exposes aggregate traffic, errors, duration, start time, status,
and schema/integration identifiers. Runtime capabilities such as process CPU,
memory and uptime vary by recipe. The Rust recipes provide HTTP metrics,
process identity, and process CPU and RSS on Linux.
It contains no request/response bodies, headers, URL lists, or user identifiers.
These claims describe the supplied helpers, not arbitrary v1 producers or
application middleware you add around them.

> [!CAUTION]
> Restrict endpoint access: operational metrics are still exposed to any
> caller that can reach it. The StatLite Metrics target sends no
> authentication credentials. Follow each guide's network/proxy and
> single-process deployment caveats.

Python helpers also enable `tracemalloc` allocation tracing, which
adds CPU and memory overhead; no added package does not mean no runtime cost.

## Memory reported by each integration

The dashboard presents one normalized process memory series. Each runtime
provides the closest useful, low-overhead value through
`runtime_heap_used_bytes`:

| Integration | Memory value |
| --- | --- |
| FastAPI, Django, and Bottle | Current Python allocations traced by `tracemalloc` |
| Express, Next.js, AdonisJS, TanStack Start, Vue/Nuxt, and SvelteKit | Current V8 heap used from `process.memoryUsage().heapUsed` |
| Go `net/http` and Gin | Current allocated Go heap from `runtime.MemStats.Alloc` |
| Axum and Actix Web on Linux | Process RSS from `/proc/self/status` |
| Spring Boot, Quarkus, and Micronaut | JVM heap used |
| StatLite self-monitoring | Current allocated Go heap |

These process measurements have integration-specific scopes. Compare trends
within a consistent setup.

Application integrations should focus on application and runtime signals they
can measure reliably. On a collocated VPS, the StatLite self target supplies
basic CPU, memory, and disk trends for the environment visible to StatLite.
Framework helpers do not need to collect host metrics. See the
[integration principles](principles.md)
and [deployment topology](../product.md#deployment-topology) for the remote
host boundary.

## Common guide structure

Framework guides use this sequence:

1. When to use the integration and whether a first-class target exists.
2. The copyable application-owned helper.
3. An established-library path only when it is materially useful, or an
   explicit statement that no additional library path is recommended.
4. Complete middleware, helper, endpoint, and exact `GET /statlite/metrics`
   behavior.
5. Required and optional fields, including status semantics.
6. StatLite YAML.
7. Verification with `curl`, `statlite inspect`, and StatLite.
8. A **Reading the dashboard** section with a representative screenshot and
   an explanation of the status cards, charts, units, and integration limits.
9. Optional metrics and deployment caveats.
10. A short **Instrumentation overhead** section where comparable measurements
    are available. Include a brief note on the test environment and workload.
    Omit pooled request latency percentiles from short, mixed-route trials.
11. Canonical references and criteria for possible future first-class support.

For a published recipe with a distinct `integration` identifier, add its
friendly label, guide path, and runtime measurement help to the dashboard's
`metricsV1Recipes` mapping and cover the presentation in the dashboard tests.

The [v1 specification](../statlite-metrics-v1.md) remains authoritative for
the wire contract. See [configuration](../configuration.md) for all StatLite
options and [target inspection](../configuration.md#discover-a-target-with-inspect)
for the bounded, read-only discovery workflow.

## Interested in a first-class integration?

StatLite keeps integrations intentionally small and bounded. When a framework
or platform has a stable, recognizable monitoring contract that maps well to
StatLite's focused metrics, a first-class integration may make sense.

If you maintain or use a framework, library, or application with a monitoring
interface that could support a reliable StatLite integration, [open an issue](https://github.com/PVRLabs/statlite/issues/new/choose)
or [start a GitHub Discussion](https://github.com/PVRLabs/statlite/discussions/new/choose).
We are happy to evaluate the contract and work with maintainers and users on a
focused integration.
