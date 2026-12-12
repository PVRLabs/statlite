# Next.js application monitoring

Use StatLite Metrics v1 for a self-hosted Next.js App Router application
running on one persistent Node.js process. The recipe observes completed
HTTP responses through Node's experimental HTTP diagnostics channels.
It needs no extra npm package or custom Next.js server. Standard and
standalone production builds are supported in the verified matrix below.
If you already monitor the application through a proxy, see the
[Caddy](../../targets/caddy.md) and [Traefik](../../targets/traefik.md) targets.

## Set up the application

1. Copy [`metrics.js`](../../../examples/nextjs-demo/metrics.js) to the application root.
2. Add the Node-only startup registration from
   [`instrumentation.js`](../../../examples/nextjs-demo/instrumentation.js)
   to your existing `register()` hook, or copy the file if you have none.
   Call `install()` from startup only. It registers the observers once
   per process.
3. Add [`app/statlite/metrics/route.js`](../../../examples/nextjs-demo/app/statlite/metrics/route.js)
   and start the production server with `METRICS=1`. Keep the metrics URL
   reachable only by trusted scrapers. If you change the scrape path, update
   the route, observer exclusion, and StatLite URL together.

The observer uses one weak reference per in-flight response and fixed
cumulative counters. Request count, status, and duration are updated together
when the response finishes. The route serves an uncached snapshot. Requests
to `/statlite/metrics` with or without query parameters are excluded.

## Configure StatLite

```yaml
targets:
  - name: nextjs-app
    type: statlite-metrics
    url: http://127.0.0.1:3000/statlite/metrics
```

Point each target directly at one process. Send a known application request
and run `statlite inspect http://127.0.0.1:3000/statlite/metrics` to verify the
endpoint. Start StatLite with the target configuration. The first usable poll
establishes a baseline. Send more application requests and confirm that the
next usable poll shows their deltas. Use the [demo probe](../../../examples/nextjs-demo/#verify-known-traffic)
to check exact counters, latency, restart identity, and scrape exclusion
after upgrading Node or Next.js.

## Read the dashboard

![StatLite dashboard for a Next.js workload showing requests, HTTP errors, average latency, V8 heap, process CPU, and a detected restart](../../images/nextjs-dashboard.webp)

The screenshot shows one Next.js production process serving pages and API
routes. Slow responses raise average latency, and the HTTP error chart
includes exact 404s within the 4xx total. The restart card records the process
restart and the request charts resume from a fresh counter baseline.

- Completed responses include cached or static output served by this process,
  route and framework errors, redirects, and streaming responses that finish.
  Redirect hops are separate HTTP requests. An exception counts as an HTTP
  error when the delivered status is 4xx or 5xx. Rendering errors after the
  server sends HTTP headers may be absent from 5xx metrics.
- Duration spans request start through Node response finish. It includes time
  spent producing a stream and measures server-side handoff for transmission.
  A client disconnect before response completion may leave the request
  uncounted. Upgraded connections supply no completed-response observation.
  Traffic served entirely by a CDN or proxy is outside the process.
- StatLite derives interval request counts, exact 404, grouped 4xx and 5xx,
  and average latency. Attention uses completed requests and 5xx from the same
  population. Process start time identifies restarts. CPU is in logical cores,
  memory is V8 heap used, and uptime is process uptime.
- UP means the process answered the scrape. Route availability, dependency
  health, and Server Action business results require their own application
  checks.

Both synchronous subscribers catch exceptions and drop failed observations.
The finish subscriber removes the request timing entry before accounting.
Timing entries use weak references, so the observer does not keep unfinished
responses alive. Runtime sampling and JSON serialization happen on scrape.
A change to the experimental event contract can reduce coverage
while the application and scrape still respond. Test known traffic on runtime
upgrades. Use a single serving HTTP listener, and review route exclusion if
you add a base path, rewrite, or scrape alias. Edge, serverless, static
export, Pages Router, and multi-process aggregation are outside this recipe.

## Verified Linux combinations

Next.js **16.5.1** and StatLite **v0.10.0** were verified on Linux amd64.
Each combination passed known traffic, diagnostics failure containment,
StatLite collection, Attention, and restart recovery.

| Node.js | Standard `next start` | Standalone `server.js` |
| --- | --- | --- |
| 24.24.0 | Passed | Passed |
| 26.15.0 | Passed | Passed |
