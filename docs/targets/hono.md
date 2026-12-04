# Hono application monitoring

Use the native `hono` target for one Node.js process serving Hono through
`@hono/node-server`. The integration uses the default classic histogram from
`@hono/prometheus`. Bun and multi-worker deployments are outside the supported
scope.

## Instrument the app

Install `hono`, `@hono/node-server`, `@hono/prometheus`, and `prom-client`.
Register the metrics endpoint first to keep scraper traffic outside the measured
application population. Register the middleware before your application routes.

```js
import { Hono } from 'hono'
import { serve } from '@hono/node-server'
import { prometheus } from '@hono/prometheus'

const app = new Hono()
const { printMetrics, registerMetrics } = prometheus({
  collectDefaultMetrics: true,
})

app.get('/metrics', printMetrics)
app.use('*', registerMetrics)
app.get('/items/:id', c => c.text('ok'))

serve({ fetch: app.fetch, hostname: '127.0.0.1', port: 3000 })
```

Keep the metrics endpoint reachable only by authorized scrapers. Use the direct
metrics URL for one process, with the URL path matching the route registered in
Hono. StatLite also filters histogram observations for that path.

## Inspect and configure StatLite

Send a request to an application route and another to an unmatched URL, then run:

```sh
curl http://127.0.0.1:3000/items/42
curl http://127.0.0.1:3000/missing
statlite inspect --type hono http://127.0.0.1:3000/metrics
```

```yaml
targets:
  - name: hono-app
    type: hono
    url: http://127.0.0.1:3000/metrics
```

A cold registry can advertise runtime capabilities before it has observed an
application request. Sending the requests above initializes the HTTP histogram
and lets StatLite verify unmatched-route coverage.

## Read the dashboard

![StatLite dashboard showing Hono requests, HTTP errors, average response time, V8 heap used, and process CPU](../images/hono-dashboard.webp)

The screenshot shows StatLite scraping `/metrics` from a single Hono process
with `collectDefaultMetrics: true`. The demo sends successful, slow, and
CPU-heavy requests alongside unmatched routes, HTTP 400s, and HTTP 500s.
The error chart includes exact 404s in the 4xx total.

Set `collectDefaultMetrics: false` for HTTP-only monitoring, or keep
`collectDefaultMetrics: true` as shown above to include process metrics.

| Signal | HTTP only | With process metrics |
| --- | --- | --- |
| Requests, exact 404s, 4xx, and 5xx | Available | Available |
| Average response time | Available with matching histogram counts and sums | Available with matching histogram counts and sums |
| Process CPU in logical cores | Unavailable | Available after two consecutive observations from the same process |
| V8 heap used in bytes | Unavailable | Available |
| Process restart detection | Unavailable | Available when the process start timestamp changes |
| Verified coverage | 5 of 8 signals | 8 of 8 signals |

Unmatched URLs count toward exact 404s and 4xx. An explicit 500 or an unhandled
exception that returns HTTP 500 counts as one request and one 5xx. Attention
checks the 5xx rate using requests and server errors from the same application
traffic, with scrape requests excluded from both totals.

Average latency divides the change in total response duration by the change in
request count. It measures time through response creation. UP means StatLite
successfully collected metrics. This exporter provides no application health
signal.

A CPU reading of 1.0 means the process used the equivalent of one logical core
over the polling interval. When the process start timestamp changes, StatLite
detects a restart and establishes a fresh counter baseline. The timestamp is
rounded to the nearest second, so two starts can share a timestamp.

See the [Hono metric reference](../metrics.md#hono-http-and-process-metrics)
for the histogram mapping and [StatLite Metrics v1](../statlite-metrics-v1.md)
for custom instrumentation.
