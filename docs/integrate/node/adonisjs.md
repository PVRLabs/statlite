# Integrate AdonisJS with StatLite Metrics

Monitor a single AdonisJS process with the [StatLite Metrics v1 profile](../../statlite-metrics-v1.md)
and the existing `statlite-metrics` target. The recipe uses AdonisJS server
middleware and Node.js built-ins. The [runnable demo](../../../examples/adonisjs-demo/)
pins AdonisJS v7 and includes a StatLite configuration.

The recipe was verified on Ubuntu 24.04 x86-64 with Node.js 25.9.0 and
AdonisJS 7.7.2. The same middleware and route also work with AdonisJS 6.21.0.

## Add the middleware and endpoint

Copy the [middleware](../../../examples/adonisjs-demo/app/middleware/statlite_middleware.js)
into `app/middleware/statlite_middleware.js` in a JavaScript app.

```js
export const metricsPath = '/statlite/metrics'

const startedAt = new Date(Date.now() - process.uptime() * 1000).toISOString()
const totals = {
  requests_total: 0,
  responses_404_total: 0,
  responses_4xx_total: 0,
  responses_5xx_total: 0,
  request_duration_seconds_total: 0,
}

let previousCpu = process.cpuUsage()
let previousTime = performance.now()
let cpuCores

export function snapshot() {
  const now = performance.now()
  const elapsedMillis = now - previousTime
  if (elapsedMillis >= 1000) {
    const cpu = process.cpuUsage()
    const usedMicros = cpu.user - previousCpu.user + cpu.system - previousCpu.system
    cpuCores = usedMicros / (elapsedMillis * 1000)
    previousCpu = cpu
    previousTime = now
  }

  return {
    schema: 'statlite-metrics/v1',
    integration: 'adonisjs',
    status: 'UP',
    started_at: startedAt,
    metrics: {
      ...totals,
      ...(cpuCores === undefined ? {} : { process_cpu_usage: cpuCores }),
      runtime_heap_used_bytes: process.memoryUsage().heapUsed,
      uptime_seconds: process.uptime(),
    },
  }
}

export default class StatLiteMiddleware {
  /**
   * @param {import('@adonisjs/core/http').HttpContext} ctx
   * @param {() => Promise<unknown>} next
   */
  async handle(ctx, next) {
    if (ctx.request.url(false) === metricsPath) {
      return next()
    }

    const started = performance.now()
    const outgoing = ctx.response.response
    outgoing.once('finish', () => {
      // AdonisJS can match a trailing slash to the same route.
      if (ctx.route?.pattern === metricsPath) return

      const status = outgoing.statusCode
      totals.requests_total++
      if (status === 404) totals.responses_404_total++
      if (status >= 400 && status < 500) totals.responses_4xx_total++
      if (status >= 500 && status < 600) totals.responses_5xx_total++
      totals.request_duration_seconds_total += (performance.now() - started) / 1000
    })
    return next()
  }
}
```

For a TypeScript app, save the file as `app/middleware/statlite_middleware.ts`.
Import `HttpContext` as a type from `@adonisjs/core/http`, declare
`let cpuCores: number | undefined`, and use
`async handle(ctx: HttpContext, next: () => Promise<unknown>)`.

Add the middleware first in the existing `server.use([...])` list in
`start/kernel.ts`. Keep your other entries. Server middleware also runs for
unmatched URLs.

```js
import server from '@adonisjs/core/services/server'

server.use([
  () => import('#middleware/statlite_middleware'),
  // Keep the rest of your server middleware here.
])
```

Add the endpoint to `start/routes.ts` before any catch-all route. Reuse your
existing router import if present.

```js
import router from '@adonisjs/core/services/router'
import { metricsPath, snapshot } from '#middleware/statlite_middleware'

router.get(metricsPath, ({ response }) => {
  return response.header('Cache-Control', 'no-store').json(snapshot())
})
```

## Configure and verify

Reserve `/statlite/metrics` exclusively for monitoring. The middleware excludes
this path for every HTTP method, so any application routes using it would be
omitted from traffic counts.

Restrict the scrape endpoint to a private network, loopback, or a reverse
proxy access rule. AdonisJS serves metrics at both `/statlite/metrics` and
`/statlite/metrics/`. Protect both variants in the reverse proxy to prevent
accidental exposure. StatLite sends no target credentials for Metrics v1.
Keep the route uncached. Start AdonisJS and inspect its base URL.

```sh
curl -fsS http://127.0.0.1:3333/statlite/metrics
statlite inspect http://127.0.0.1:3333
```

Expect inspection to identify `statlite-metrics`. Save this as `statlite.yaml`
and start StatLite with `statlite --config ./statlite.yaml`.

```yaml
server:
  listen: "127.0.0.1:9090"

storage:
  sqlite_path: "./statlite.sqlite"

polling:
  interval: "30s"

targets:
  - name: adonisjs-app
    type: statlite-metrics
    url: http://127.0.0.1:3333/statlite/metrics
```

Compare HTTP counters after inspection and the first poll. Request a working
URL, an unmatched URL, and, in the demo, a route that throws. These responses
add three requests, one exact 404, one 4xx, and one 5xx. The demo's
`/case/slow` adds about 1.25 seconds of cumulative duration for one request.
Direct scrapes and StatLite polling leave all HTTP counters and cumulative
duration unchanged, including scrapes with a query string or trailing slash.

## Read the dashboard

| Signal | Coverage |
| --- | --- |
| Requests | Completed responses observed by server middleware |
| Exact 404s | Both registered routes returning 404 and unmatched URLs |
| 4xx | All completed 4xx responses, including 404s |
| 5xx | All completed 5xx responses, including exceptions rendered as 500s |
| Average response time | Cumulative duration delta divided by request delta. Timing ends at the Node.js response finish event. |
| Process CPU | User plus system CPU in logical cores, available after a sampling interval of at least one second |
| V8 heap used | Current runtime heap in bytes |
| Process restarts | Process start time and uptime help StatLite establish a new counter baseline |

The required `status: 'UP'` indicates the app can serve the snapshot. Include
`database_status` only if you have an authoritative, inexpensive or cached
dependency check. Request and 5xx deltas from this same population feed
[Attention's elevated 5xx check](../../attention.md) once the configured
thresholds and poll coverage are met.

## Deployment limits

- Point StatLite directly at one persistent Node.js process. A load-balanced
  endpoint can mix independent counters and process identities.
- Coverage begins at the server middleware and ends when Node.js finishes
  writing the response. Proxy-generated responses, traffic handled outside
  AdonisJS, and connections aborted before finish are outside this scope.
- Scrapes read local counters and process values. The recipe does not collect
  host metrics or make database or network calls.

## Why a Metrics v1 recipe?

Single-process tests paired `@julr/adonisjs-prometheus` 1.4.0 with AdonisJS
6.21.0 and exporter 2.1.0 with AdonisJS 7.7.2. Both tested versions omit HTTP
completion events when there is no matched route. A registered handler
returning 404 was counted, while an unmatched URL returning 404 was omitted.
In the same test batch, the exporter recorded five requests and one 5xx out
of six actual responses. That changes the server error rate from 1/6
(16.7%) to 1/5 (20%) when comparing the exporter with all responses.

Both versions used only the nanosecond component of the
`process.hrtime()` duration tuple. The whole-second component was discarded.
A request taking about 1.25 seconds was reported as approximately 0.25
seconds in the duration histogram. The lost seconds can bias interval
average latency downward and make slow responses appear faster.

To reproduce, install either exact framework and exporter pair in an
AdonisJS app and configure the exporter provider with `node ace configure
@julr/adonisjs-prometheus`. In its Prometheus config, enable
`httpCollector({ excludedRoutes: ['/metrics'] })`, keep exact status codes,
and use the `/metrics` endpoint. Add a registered handler returning 404 and
another that awaits `setTimeout(1250)` from `node:timers/promises` before
returning 200. Scrape before and after requesting those routes and a URL
with no match. Compare the HTTP status and client elapsed time with the
`http_request_duration_seconds_count` and `http_request_duration_seconds_sum`
deltas for each route and status. Look for a leading underscore when the
prefix is empty, or an application prefix if configured. The installed
package’s `build/src/collectors/http_collector.js` contains the route exclusion
and duration conversion used by the tested versions.

Native integration can be reconsidered if these limitations are resolved.
See the [exporter project and source](https://github.com/Julien-R44/adonisjs-prometheus),
the [AdonisJS package listing](https://packages.adonisjs.com/packages/prometheus),
and the [upstream issue tracker](https://github.com/Julien-R44/adonisjs-prometheus/issues).
