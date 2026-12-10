# Next.js Metrics v1 demo

This App Router fixture exposes process-local HTTP and runtime metrics at
`/statlite/metrics`. See the [Next.js guide](../../docs/integrate/node/nextjs.md)
for supported versions, setup, and metric scope.

Use Node.js 24.24.0 or 26.15.0. Install the locked dependencies and build
the standard production server:

```sh
export NEXT_TELEMETRY_DISABLED=1
npm ci
npm run build
METRICS=1 npm start -- --hostname 127.0.0.1
```

In a second terminal, from this directory:

```sh
curl -fsS http://127.0.0.1:3000/api/case/ok
statlite --config statlite.yaml
```

Open `http://127.0.0.1:9090` and generate traffic after the first usable poll.

## Verify known traffic

Run the tests and probe on a production build. Python 3 manages a temporary
server on loopback port 19115 and writes traffic results and raw scrape
snapshots to the output directory.

```sh
node --test metrics.test.mjs
out=$(mktemp -d)
python3 probe.py start "$out/start"

STANDALONE=1 npm run build
cp -R public .next/standalone/public
cp -R .next/static .next/standalone/.next/static
python3 probe.py standalone "$out/standalone"
```

The standalone package needs those asset copies when it serves files itself.
To run it outside the probe:

```sh
HOSTNAME=127.0.0.1 PORT=3000 METRICS=1 node .next/standalone/server.js
```
