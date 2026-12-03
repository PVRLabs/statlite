# Monitor Vue/Nuxt with StatLite

Use the [StatLite Metrics v1](../../statlite-metrics-v1.md) recipe to monitor
requests, exact 404s, 4xx, 5xx, average latency, process CPU, V8 heap and
restarts. It uses Nitro and built-in Node.js APIs. The
[Vue/Nuxt demo](../../../examples/vue-nuxt-demo/) includes the instrumentation,
a production build and a StatLite configuration.

## Run on a persistent Node.js server

The recipe was verified with Nuxt 4.6.3, Nitro 2.13.5 and Node.js 24.15.0
on Linux x86_64. Run one persistent production process with the Nitro
`node-server` preset. The recipe's counters describe that one process.

Copy these three files from the demo into the same locations under your Nitro
server directory. Nuxt discovers the plugin and route during its build.

| File | Purpose |
| --- | --- |
| [`server/utils/statlite-metrics.ts`](../../../examples/vue-nuxt-demo/server/utils/statlite-metrics.ts) | Aggregates HTTP counters and snapshots process signals |
| [`server/plugins/statlite-metrics.ts`](../../../examples/vue-nuxt-demo/server/plugins/statlite-metrics.ts) | Starts timing in the Nitro request hook and records final status at Node's response `finish` event |
| [`server/routes/statlite/metrics.get.ts`](../../../examples/vue-nuxt-demo/server/routes/statlite/metrics.get.ts) | Serves an uncached JSON snapshot at `/statlite/metrics` |

Use `nitro: { preset: 'node-server' }` in your existing Nuxt configuration.
The example assumes the app runs at the site root. If you change the metrics
path, update both the route and the excluded path in the helper. Build and
run your app with its production scripts.

```sh
npm run build
NODE_ENV=production NITRO_HOST=127.0.0.1 NITRO_PORT=3000 node .output/server/index.mjs
```

This loopback setup assumes StatLite runs on the same host. Keep
`/statlite/metrics` on a private network or deny access to it at the public
proxy. The `statlite-metrics` target sends no authentication credentials.

## Configure StatLite

Add the target to [your configuration](../../configuration.md).

```yaml
targets:
  - name: vue-nuxt
    type: statlite-metrics
    url: http://127.0.0.1:3000/statlite/metrics
```

Inspect the app from the StatLite host with
`statlite inspect http://127.0.0.1:3000`. Send application requests and wait
for two usable polls to see counter deltas and average latency. The demo has
[a smoke-check sequence](../../../examples/vue-nuxt-demo/#verify-the-demo)
with expected status codes and counter changes.

## Reading the dashboard

![StatLite dashboard showing Vue/Nuxt request counts, HTTP errors, average latency, process CPU and V8 heap](../../images/vue-nuxt-dashboard.webp)

- **Status cards** show the application status reported by the recipe, the
  process start time, any detected restart, and the outcome of StatLite's
  scrapes. The demo leaves database health unreported.
- **Requests and HTTP errors** show completed responses between observations.
  The 404 line is a subset of 4xx. The 5xx line includes completed error
  responses from unhandled exceptions.
- **Average latency** shows the mean time to complete the responses counted
  in each interval. Intervals with no requests have no latency value.
- **Process runtime** shows V8 heap used and process CPU. On the CPU axis,
  `0.10` cores means 10% of one logical CPU averaged over the interval.
- **Recent events and Latest snapshot** show recorded events and the most
  recent collection result, including its raw cumulative counters.

See the [dashboard guide](../../dashboard.md) for details on time ranges and
counter deltas.

## What the recipe observes

The instrumentation counts completed HTTP responses from the Nitro process,
including SSR, API routes, final error responses, Nitro-served assets and
cache hits. It excludes the scrape path, including query variants, and
responses that abort before `finish`. In-process Nitro dispatch produces a
synthetic response and adds no request. A real loopback HTTP call crosses the
listener and counts as its own request.

Latency covers time from the Nitro request hook to Node's response
`finish` event. CPU measures process CPU cores averaged between snapshots.
Every request to the metrics endpoint advances the CPU sampling baseline,
so an extra scrape can shorten the interval represented by StatLite's next
CPU sample. V8 heap records `process.memoryUsage().heapUsed`. Uptime and the stable
`started_at` timestamp support restart detection. The sample's `UP`
status reports that the process can serve the profile. Use a separate
application-owned signal for dependency health when available.

## Instrumentation overhead

The recipe adds zero runtime dependencies and uses fixed-size aggregate
counters with no per-route metric cardinality. All eight core signals were
verified on the tested stack.

| Measurement | Uninstrumented | Metrics v1 |
| --- | ---: | ---: |
| Median idle RSS across trials | 78.4–79.1 MiB | 78.9–79.4 MiB |
| Median loaded RSS across trials | 83.5–83.7 MiB | 83.7–83.9 MiB |
| Process CPU per 320 requests | 0.50–0.52 s | 0.53–0.56 s |
| p95 request latency | 14.62–16.77 ms | 16.50–17.65 ms |
| Short throughput run | 515–591 requests/s | 402–589 requests/s |

The JSON payload was about 370 bytes, with trial median scrape times of
0.79–1.06 ms. Additional deployed files totaled
about 2.3 KB excluding source maps. These are observations from a
single-vCPU, 512 MiB Linux VM with no swap. Measurements vary with the
application, workload and deployment. [Measurement methodology](#measurement-methodology)

### Measurement methodology

The feasibility experiment compared two production builds of the same app,
with identical runtime pins and routes. Three alternating trials per build
used 64 warm-up requests and a four-second workload of 320 requests equally
split across SSR, API, warmed cache and static assets at concurrency four.
The fixed workload provided request latency samples, followed by a separate
400-request throughput run at concurrency four. RSS and user plus system
CPU were read from Linux `/proc`. Scrape measurements ran separately. Deployment size compares
regular files in the built output, excluding source maps for the figure shown.

## Monitor a static Vue or Nuxt site

For Vue/Vite build output or a generated Nuxt site served directly by Caddy,
use the [Caddy per-host target](../../targets/caddy.md) with a named HTTPS
host, per-host metrics and the exact emitted host label. Direct
`file_server` serving was verified with Caddy 2.11.4. An SPA fallback that
returns 200 appears as a successful response in Caddy's metrics. In the
Caddy guide's same-host setup, keep the global metrics settings and use a
site block like this.

```caddyfile
app.example.com {
    root * /srv/vue-nuxt-site
    file_server
}
```

If the site is routed through a dedicated Traefik service, use the
[Traefik per-service target](../../targets/traefik.md) with its
provider-qualified service label. These targets report traffic, errors and
latency at the server or proxy. Browser navigation, JavaScript errors and
client rendering require browser-side instrumentation.
