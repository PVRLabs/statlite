# Monitor Gin with StatLite

Use [StatLite Metrics v1](../../statlite-metrics-v1.md) to monitor application
requests, exact 404s, grouped HTTP errors, average latency, application status,
allocated Go heap, estimated CPU, and restarts. The
[runnable demo](../../../examples/go-gin-demo/) was tested with Go 1.27.4 and Gin 1.12.0.

## Add the helper

| File | Purpose |
| --- | --- |
| [`statlite.go`](../../../examples/go-gin-demo/statlite.go) | Records HTTP responses and serves Metrics v1 snapshots |
| [`main.go`](../../../examples/go-gin-demo/main.go) | Shows how to wire the middleware and scrape endpoint |
| [`statlite.yaml`](../../../examples/go-gin-demo/statlite.yaml) | Configures StatLite to poll the demo |

Copy `statlite.go` into your application and use your package name.
The helper uses Gin and the Go standard library.
Snapshots expose aggregate counters and runtime samples. StatLite polls the
endpoint directly, and the helper makes no outbound requests.

## Register recovery in the required order

Capture the process start identity once during application setup and inject it
into the recorder. Rebuilding or re-registering middleware in that process
must reuse the same value. A new process gets a new value. The helper retains
the original `time.Now()` value for monotonic uptime calculations and a UTC
wall-clock copy for `started_at`.

```go
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	processStartedAt := time.Now()
	recorder := newStatLiteRecorder(processStartedAt, "UP")

	engine := gin.New()
	engine.Use(recorder.middleware)
	engine.Use(gin.Recovery())
	engine.GET(statLiteMetricsPath, recorder.metricsHandler)
	engine.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, "hello\n")
	})

	log.Fatal(engine.Run("127.0.0.1:8080"))
}
```

The order is significant. The StatLite middleware must be registered before
`gin.Recovery()` so it resumes after recovery has written a 500 for a panic
that occurred before response commitment. Do not use `gin.Default()` and then
append the StatLite middleware: `gin.Default()` installs recovery first, which
puts recovery outside middleware added later and prevents the StatLite code
after `c.Next()` from recording the recovered request.

The application supplies the status shown by StatLite. The demo reports
`UP` and leaves database health unreported.

## Status, recovery, and writer behavior

After downstream handlers and recovery return, the middleware reads
`c.Writer.Status()`. Normal responses, Gin's framework 404, other 4xx
responses, and ordinary 5xx responses therefore use Gin's final observable
status. A 404 increments both the 404 and 4xx counters. An implicit response
is 200.

The recovery claim is limited to panics before response commitment. If a
handler writes a response and then panics, recovery cannot reliably replace
the committed status. The middleware records the final status that Gin and the
server expose. It neither rewrites that response nor synthesizes a 500.

The helper never replaces or decorates `c.Writer`, so normal HTTP streaming
and flushing remain Gin's responsibility. Before routing, it excludes requests
that advertise a conventional HTTP Upgrade handshake with both a non-empty
`Upgrade` header and an `upgrade` token in `Connection`. This includes rejected
upgrade attempts that ultimately return an ordinary 400, 404, or 500. The
helper deliberately prefers that omission to timing a connection that might
become a long-lived raw protocol session or recording Gin's default status for
a handshake written after hijacking.

This request-header check does not detect arbitrary raw hijacks that omit the
conventional upgrade headers. Such hijacks are outside the certified metrics
path. Applications using them must exclude or instrument those routes
themselves. WebSocket clients normally advertise the conventional handshake
and are covered by the helper's pre-routing exclusion.

Requests whose URL path is exactly `/statlite/metrics` are excluded from all
application request counters and duration, including requests with a query
string. The endpoint returns the current inexpensive process-local snapshot.

## Configure and protect the scrape

Add the target to [your StatLite configuration](../../configuration.md).

```yaml
targets:
  - name: go-gin-demo
    type: statlite-metrics
    url: http://127.0.0.1:8080/statlite/metrics
```

The endpoint exposes operational data. Use loopback for a same-host collector
or a private listener and network access controls for a separate collector.
The collector and `statlite inspect` send no target credentials. On public
proxy listeners, block all paths that can reach the scrape handler, including
aliases created by rewrites. Verify from the public side that those paths
are denied.

## Run and verify

Run `go run .` from the [demo directory](../../../examples/go-gin-demo/).
In a second terminal, inspect the scrape and start StatLite from that directory.

```sh
statlite inspect http://127.0.0.1:8080/statlite/metrics
statlite --config statlite.yaml
```

Inspect should identify `statlite-metrics`. Open <http://127.0.0.1:9090> and
wait for a successful poll. From another terminal, compare snapshots before
and after three application requests.

```sh
app=http://127.0.0.1:8080
scrape="$app/statlite/metrics"
curl -fsS "$scrape"
curl -fsS "$app/"
curl -sS -o /dev/null -w '%{http_code}\n' "$app/missing"
curl -sS -o /dev/null -w '%{http_code}\n' "$app/failure"
curl -fsS "$scrape"
```

With no other application traffic, the second snapshot has three more
requests, one more exact 404, one more 4xx, and one more 5xx. Scrapes leave
the HTTP counters and total duration unchanged. Wait for a successful poll
to see the deltas. If StatLite polls while you send the three requests, the
deltas can be split across intervals.

## Reading the dashboard

![StatLite dashboard showing Gin requests, HTTP errors, average latency, allocated Go heap, and process CPU](../../images/gin-dashboard.webp)

- **Status cards** show the application's reported status, process start time,
  any detected restart, and the outcome of StatLite's polls. The demo leaves
  database health unreported.
- **Requests and HTTP errors** show response counts between polls. The 404
  line is part of the 4xx total. The 5xx line includes panics that Gin recovers
  before the response is committed.
- **Average latency** shows mean handler time, including downstream middleware,
  for responses recorded in the interval. Intervals without requests have no
  latency value.
- **Process runtime** shows allocated Go heap and estimated Go application and
  garbage-collection CPU. The heap value includes allocated objects awaiting
  collection. OS RSS measures resident process memory. A reading of `0.10`
  cores represents 10% of one logical CPU over the sampling interval.
- **Recent events and Latest snapshot** show recorded events and the most
  recent poll, including cumulative counters.

See the [dashboard guide](../../dashboard.md) for time ranges and counter deltas.

## Instrumentation overhead

The helper adds no runtime dependencies beyond Gin and keeps five cumulative
HTTP values and fixed-size process state. In three paired trials, it added
less than 1 MiB of idle and loaded application RSS and 28 KiB to the stripped
Linux executable. Application CPU varied between trials.

In two follow-up pairs with instrumentation enabled, 30-second polling added
less than 0.2 MiB to the median loaded application RSS, with no consistent
material increase in application CPU.

> Go 1.27.4 and Gin 1.12.0 on a single-vCPU, 512 MiB Linux VM. Four clients
> sent mixed HTTP traffic. The polling comparison used 192,000 requests
> over about 65 seconds per trial and measured the application process only.

## Deployment limits

Each target should poll one stable application process. Concurrent requests
share one recorder. Independent processes have separate counters and start
identities, so a load-balanced scrape URL can produce misleading deltas and
apparent restarts.

See the [runnable Gin demo](../../../examples/go-gin-demo/) for the complete
routes, configuration, and framework-level tests.
