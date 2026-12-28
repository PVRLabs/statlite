# Monitor SvelteKit with StatLite

Use [StatLite Metrics v1](../../statlite-metrics-v1.md) to monitor application
requests, exact 404s, 4xx, 5xx, average latency, process CPU, V8 heap, and
restarts. The [runnable demo](../../../examples/sveltekit-demo/) includes the
server hook and StatLite configuration. The recipe was verified with SvelteKit
2.48.5, adapter-node 5.4.0, and Node.js 24.15.0.

## Set up an adapter-node server

Install the [Node adapter](https://svelte.dev/docs/kit/adapter-node) in your
SvelteKit project.

```sh
npm install -D @sveltejs/adapter-node
```

In `svelte.config.js`, set `kit.adapter` and retain your other settings.

```js
import adapter from '@sveltejs/adapter-node'

export default {
  kit: { adapter: adapter() },
}
```

Run one persistent production process per scrape target.

## Add the Metrics v1 hook

| File | Purpose |
| --- | --- |
| [`src/lib/server/statlite-metrics.js`](../../../examples/sveltekit-demo/src/lib/server/statlite-metrics.js) | Holds five cumulative HTTP counters and samples the Node process |
| [`src/hooks.server.js`](../../../examples/sveltekit-demo/src/hooks.server.js) | Serves private snapshots and times application responses |

Copy both files into the same locations in your project. If you already have
a server hook, copy the imports, path constant, and `metrics` function into
your existing file. Rename your existing `handle` function or binding to
`applicationHandle` and compose the handlers in this order. Keep any other
hook exports.

```js
import { sequence } from '@sveltejs/kit/hooks'

export const handle = sequence(metrics, applicationHandle)
```

The `metrics` hook starts a timer before `await resolve(event)`, then records
the returned `response.status` and elapsed time before returning the response.
Keep `metrics` first in `sequence()` so it also measures downstream hooks and
captures responses they return early, including authentication denials.

For the scrape, `metrics` requires an exact pathname match on both the Kit
event URL and the original Node request target exposed through
`event.platform.req.url` by adapter-node. The query string is ignored. Kit can
rewrite `event.url` for data and remote requests, and the Fetch request URL
can already reflect URL normalization. When the original Node target is
unavailable or fails the match, the hook leaves request handling to the app.
A canonical GET returns JSON with `Cache-Control: no-store`. Other methods
that reach the hook on that path get 405 with `Allow: GET`. These scrape
requests leave HTTP counters and duration unchanged.

## Configure and protect the scrape

Add the target to [your StatLite configuration](../../configuration.md).

```yaml
targets:
  - name: sveltekit
    type: statlite-metrics
    url: http://127.0.0.1:3000/statlite/metrics
```

The metrics handler runs before downstream authentication, and the collector
sends no target credentials. Bind the Node listener to loopback for a
same-host collector. For a separate collector, use a private listener and
network access controls. On every public proxy listener, deny the scrape
pathname and its descendants for every HTTP method, regardless of query
string. Cover all public paths that can be rewritten to the upstream scrape
path. Apply the restriction before forwarding, using the proxy's routing and
normalization rules. The original Node request target is the path received
from the proxy after any rewrite. Disable caching on any private proxy
route to the exporter.

For a build with `kit.paths.base` set to `/app`, set the target URL to
`http://127.0.0.1:3000/app/statlite/metrics`. Preserve `/app` when forwarding
to that build. For example, if the proxy also rewrites `/site/` to `/app/`,
block `/site/statlite/metrics` and `/app/statlite/metrics`, including their
descendants. Check the deployed proxy from the public side as well as from
the collector's network. Application routes should work publicly, while
each scrape name and its data-route variant should be denied without a
redirect to the exporter. For the example mount and rewrite, substitute
your public URL and run these checks from outside the private network.

```sh
public=https://app.example.com
curl -si "$public/app/"
curl -si "$public/site/statlite/metrics?check=1"
curl -si "$public/app/statlite/metrics/__data.json"
```

The page should load and the two scrape probes should return the proxy's
denial response. Verify HEAD and POST against the same public paths.

## Run and verify

Build and run the generated server. This example uses a same-host collector.

```sh
npm run build
NODE_ENV=production HOST=127.0.0.1 PORT=3000 node build/index.js
```

From a second terminal, use the exact scrape URL in your configuration.

```sh
app=http://127.0.0.1:3000
scrape="$app/statlite/metrics"
curl -fsS -i "$scrape"
statlite inspect "$scrape"
statlite --config ./statlite.yaml
```

Inspect should identify `statlite-metrics`. Open
<http://127.0.0.1:9090>, wait for a successful poll, then send traffic from
another terminal. For a subpath build, include the base in `app`.

```sh
app=http://127.0.0.1:3000
scrape="$app/statlite/metrics"
curl -fsS "$scrape"
curl -sS -o /dev/null -w '%{http_code}\n' "$app/"
curl -sS -o /dev/null -w '%{http_code}\n' "$app/does-not-exist"
curl -fsS "$scrape?check=1"
curl -sSi -X POST "$scrape"
curl -sSI "$scrape"
```

For the demo, the application requests add two requests, one exact 404,
and one 4xx. The query-string scrape returns fresh counters, and POST and
HEAD return 405. Wait for the next successful poll to see the interval
deltas.

## Reading the dashboard

![StatLite dashboard showing SvelteKit requests, HTTP errors, average latency, heap, and CPU](../../images/sveltekit-dashboard.webp)

- **Status cards** show reported application status, the process start
  time, detected restarts, and scrape health. `UP` indicates exporter
  availability. The recipe leaves database health unreported.
- **Requests and HTTP errors** show counts between usable polls. Exact
  404s are included in 4xx. The same request and 5xx deltas feed
  [Attention's elevated 5xx check](../../attention.md).
- **Average latency** divides the interval change in cumulative duration
  by the request delta. An interval with zero requests has no latency value.
- **Process runtime** shows current V8 heap used in bytes from
  `process.memoryUsage().heapUsed`, and user plus system process CPU
  averaged in cores. A reading of 0.10 cores represents 10% of one logical
  CPU. CPU is omitted before a one-second sampling window is available.
  A scrape advances the CPU baseline when at least one second has elapsed,
  so manual scrapes can change StatLite's sampling interval.

See the [dashboard guide](../../dashboard.md) for time ranges and counter deltas.

## What the recipe observes

The hook counts responses returned through it, including SSR, API routes,
downstream denials, and route errors converted to responses within
`resolve`. Timing runs from the hook to response availability. Body
transfer, stream failures, and disconnects after that point are outside
the measurement.

Adapter-served assets and prerendered pages bypass the hook. Kit's pre-hook
URL normalization, build-time prerendering, same-process `event.fetch`
subrequests, and proxy-generated responses are also outside the measured
population. Independent HTTP calls to the listener can count separately.

Exceptions that escape a downstream hook contribute zero to requests,
errors, and duration, even when Kit subsequently sends an error response.
Attention uses the same counted population. Keep the application's error
reporting for those failures. Use a proxy or Node HTTP observer when you
need transport-level counts and timing.

Counters and process samples belong to one process. Point each target at a
stable process so polls have continuous counters and meaningful restart
identity. Static hosting, cold-start serverless and edge deployments, and
load-balanced workers fall outside the recipe.

## Instrumentation overhead

The recipe adds zero runtime dependencies and keeps five fixed-size
cumulative counters. The Linux feasibility fixture gave these ranges
across six paired trials.

| Measurement | Uninstrumented | Metrics v1 |
| --- | ---: | ---: |
| Median idle RSS across trials | 67.00–67.71 MiB | 67.52–68.01 MiB |
| Median loaded RSS across trials | 74.20–74.62 MiB | 74.05–75.12 MiB |
| Process CPU per 320 requests | 0.26–0.46 s | 0.26–0.32 s |
| Short throughput run | 437–951 requests/s | 527–1,011 requests/s |

The instrumented build added about 7 KB excluding source maps. Scrape
payloads were 363–374 bytes, with trial median loopback times of
0.54–1.57 ms. HTTP CPU and latency varied across trials.

> The tests used a one-vCPU, 512 MiB Linux VM with no swap. The paced
> workload sent 320 requests over four seconds at concurrency four. Half
> targeted SSR or API routes, and half bypassed the hook through static
> serving or prerendering. Throughput came from a separate 400-request
> burst. The comparison predates the original-path check, which runs only
> when the Kit event pathname matches the scrape path.

## References

- [StatLite Metrics v1 specification](../../statlite-metrics-v1.md)
- [StatLite configuration](../../configuration.md)
- [SvelteKit adapter-node deployment](https://svelte.dev/docs/kit/adapter-node)
- [SvelteKit hook composition](https://svelte.dev/docs/kit/@sveltejs-kit-hooks#sequence)
