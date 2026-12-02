# Native Hono integration smoke test

Run with Node.js 25.9.0 from the repository root.

```sh
go build -o /tmp/statlite-hono ./cmd/statlite
npm --prefix test/integration/hono ci --ignore-scripts --no-audit --no-fund
STATLITE_BIN=/tmp/statlite-hono node --test test/integration/hono/smoke.test.cjs
```

The fixture instruments the scrape route to verify collector-side exclusion.
The public integration certification workflow runs this test on Ubuntu.
