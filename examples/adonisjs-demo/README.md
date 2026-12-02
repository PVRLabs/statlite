# AdonisJS StatLite Metrics demo

This AdonisJS v7 demo accompanies the
[AdonisJS integration guide](../../docs/integrate/node/adonisjs.md).
Reuse the [server middleware](app/middleware/statlite_middleware.js) and
[metrics route](start/routes.js) as shown in the guide. Reserve
`/statlite/metrics` exclusively for monitoring because the middleware
excludes it for every HTTP method. If you use a reverse proxy, apply access
restrictions to both `/statlite/metrics` and `/statlite/metrics/`.

## Run the demo

From this directory, use Node.js 25.9.0 and install the pinned dependencies.

```sh
npm ci
NODE_ENV=production HOST=127.0.0.1 PORT=3333 npm start
```

From the StatLite repository root, start StatLite with the demo configuration.

```sh
go run ./cmd/statlite --config examples/adonisjs-demo/statlite.yaml
```

Open <http://127.0.0.1:9090>. The demo polls every 10 seconds. Use a
30-second or longer interval in production.

## Verify the demo

After the first poll, run these commands from another terminal.

```sh
curl -fsS http://127.0.0.1:3333/statlite/metrics
curl -sS -o /dev/null -w '%{http_code} %{time_total}\n' http://127.0.0.1:3333/case/slow
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3333/missing
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3333/case/crash
curl -fsS 'http://127.0.0.1:3333/statlite/metrics?check=1'
```

Expect HTTP 200, 404, and 500 from the three application requests.
`/case/crash` intentionally throws and may log an error. Between snapshots,
total requests increase by three, and exact 404, 4xx, and 5xx each increase
by one. The slow request alone adds about 1.25 seconds to cumulative
duration. Direct scrapes and StatLite polls add no HTTP traffic. The next
poll shows the changes in the dashboard.
