# TanStack Start StatLite Metrics demo

This production Node.js demo accompanies the
[TanStack Start integration guide](../../docs/integrate/node/tanstack-start.md).
To reuse the instrumentation, copy [the metrics helper](src/statlite-metrics.ts)
and [the server entry](src/server.ts) into your application. The guide explains
how to wrap an existing entry and keep the scrape endpoint private.

## Run the demo

From this directory, use Node.js 24.23.0 and install the pinned dependencies:

```sh
npm ci
npm run build
NODE_ENV=production HOST=127.0.0.1 PORT=3000 npm start
```

From the repository root, start StatLite with the demo configuration:

```sh
go run ./cmd/statlite --config examples/tanstack-start-demo/statlite.yaml
```

Open <http://127.0.0.1:9090>. The demo polls every 10 seconds. Use a 30-second
or longer interval in production.

## Verify the demo

After the first poll, run these commands in another terminal:

```sh
curl -fsS http://127.0.0.1:3000/statlite/metrics
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3000/
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3000/missing
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3000/case/crash
curl -fsS 'http://127.0.0.1:3000/statlite/metrics?check=1'
```

Expect HTTP 200, 404, and 500 from the three application requests. The
exception at `/case/crash` intentionally produces an error in the application
log. Between the two snapshots, total requests increase by three, and 404,
4xx, and 5xx each increase by one. Direct scrapes and StatLite polls leave
the HTTP counters and cumulative duration unchanged. Check the dashboard
after the next poll for traffic, errors, average latency, CPU, and V8 heap.
