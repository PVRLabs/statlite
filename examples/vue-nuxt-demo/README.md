# Vue/Nuxt StatLite Metrics demo

This Nuxt 4 production demo accompanies the
[Vue/Nuxt integration guide](../../docs/integrate/node/vue-nuxt.md).

## Run the demo

Use Node.js 24.15.0 to build and run the demo from this directory.

```sh
npm ci
npm run build
NODE_ENV=production NITRO_HOST=127.0.0.1 NITRO_PORT=3000 npm start
```

Start StatLite with the demo configuration from the repository root.

```sh
go run ./cmd/statlite --config examples/vue-nuxt-demo/statlite.yaml
```

Open <http://127.0.0.1:9090>. The demo polls every 10 seconds. Use 30 seconds
or longer in production.

## Verify the demo

After the first poll, run the checks in another terminal.

```sh
curl -fsS http://127.0.0.1:3000/statlite/metrics
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3000/
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3000/missing
curl -sS -o /dev/null -w '%{http_code}\n' 'http://127.0.0.1:3000/api/case?kind=throw'
curl -fsS 'http://127.0.0.1:3000/statlite/metrics?check=1'
```

Expect 200, 404 and 500 from the application requests. The final request
returns a snapshot with three more total requests and one more exact 404,
4xx and 5xx. The deliberate exception is logged by Nuxt. StatLite polls and
direct scrapes leave the HTTP counters and cumulative duration unchanged.
