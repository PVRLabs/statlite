# SvelteKit Metrics v1 demo

This companion to the [SvelteKit integration guide](../../docs/integrate/node/sveltekit.md)
serves an SSR page, a health endpoint, and a private StatLite Metrics v1
snapshot from an adapter-node production build.

## Run the demo

Use Node.js 24 and an installed [StatLite binary](../../docs/install.md).

```sh
npm ci
npm run build
HOST=127.0.0.1 PORT=3000 node build/index.js
```

In a second terminal in this directory, check the exporter and start StatLite.

```sh
statlite inspect http://127.0.0.1:3000/statlite/metrics
statlite --config statlite.yaml
```

Open <http://127.0.0.1:9090>. After the first successful poll, send this
traffic and wait for the next poll.

```sh
curl -i http://127.0.0.1:3000/
curl -i http://127.0.0.1:3000/api/health
curl -i http://127.0.0.1:3000/missing
curl -i 'http://127.0.0.1:3000/statlite/metrics?check=1'
```

Expect statuses 200, 200, 404, and 200. The application requests add three
requests, one exact 404, one 4xx, and zero 5xx. The scrape adds zero requests
and returns `Cache-Control: no-store`. A POST or HEAD to the scrape path
returns 405 and also adds zero requests. Use the adapter-node production
command for verification. The hook requires the original Node request
target exposed by adapter-node.

## Run under a subpath

Rebuild with `DEMO_BASE_PATH=/app npm run build` and restart with the same
production command. Prefix the application URLs with `/app` and update the
target URL in `statlite.yaml` to
`http://127.0.0.1:3000/app/statlite/metrics` before restarting StatLite.
See the [guide's proxy checks](../../docs/integrate/node/sveltekit.md#configure-and-protect-the-scrape)
before serving traffic through a public proxy.
