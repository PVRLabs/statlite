# Monitor Go net/http with StatLite

Use [StatLite Metrics v1](../../statlite-metrics-v1.md) to monitor application
requests, exact 404s, grouped HTTP errors, average latency, application status,
allocated Go heap, estimated CPU, and restarts. The
[runnable demo](../../../examples/go-net-http-demo/) was tested with Go 1.27.4.

## Add the helper

| File | Purpose |
| --- | --- |
| [`statlite.go`](../../../examples/go-net-http-demo/statlite.go) | Records HTTP responses and serves Metrics v1 snapshots |
| [`main.go`](../../../examples/go-net-http-demo/main.go) | Shows how to wire the middleware and scrape endpoint |
| [`statlite.yaml`](../../../examples/go-net-http-demo/statlite.yaml) | Configures StatLite to poll the demo |

Copy `statlite.go` into your application and use your package name.
The helper uses only the Go standard library.
Snapshots expose aggregate counters and runtime samples. StatLite polls the
endpoint directly, and the helper makes no outbound requests.

## Register the endpoint and middleware

Capture the process start identity once during application setup and inject it
into the recorder. Rebuilding or re-registering the recorder in that process
must reuse the same value. The helper retains the original `time.Now()` value
for monotonic uptime calculations and keeps a separate UTC wall-clock copy for
the serialized `started_at` field.

```go
package main

import (
	"fmt"
	"log"
	"net/http"
	"time"
)

func main() {
	processStartedAt := time.Now()
	recorder := newStatLiteRecorder(processStartedAt, "UP")

	mux := http.NewServeMux()
	mux.HandleFunc(statLiteMetricsPath, recorder.metricsHandler)
	mux.HandleFunc("/", func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/" {
			http.NotFound(w, req)
			return
		}
		_, _ = fmt.Fprintln(w, "hello")
	})

	server := &http.Server{
		Addr:              "127.0.0.1:8080",
		Handler:           recorder.middleware(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}
```

The application supplies the status shown by StatLite. The demo reports
`UP` and leaves database health unreported.

## Endpoint and response status behavior

`GET /statlite/metrics` returns the snapshot. The demo registers the handler
by path, so the route also accepts other methods. The middleware compares
`req.URL.Path`, leaving requests to that path out of application counters
and duration even when they have a query string.

Informational 1xx headers other than 101 are forwarded without becoming the
final recorded status. A 101 Switching Protocols response is terminal, as are
the first 2xx through 5xx `WriteHeader`, the first `Write`, or a flush before a
final header. A write or initial flush commits an implicit 200, matching
`net/http`. A handler that returns without writing is also recorded as an
implicit 200. A completed 404 increments both the 404 and 4xx counters. The
middleware records once after a handler returns.

The helper deliberately does not recover panics. Its record call is not
deferred, so an escaping panic with no completed response is not misreported as
an implicit 200. The `net/http` server's outer panic recovery cannot provide a
reliable final 500 to this inner wrapper. If an application wants recovered
panics counted, place its recovery middleware inside the StatLite middleware
and have recovery write 500 before returning:

```go
handler := recorder.middleware(applicationRecovery(mux))
```

## ResponseWriter compatibility boundary

The wrapper preserves `http.Flusher` and `http.Hijacker` only when the
underlying writer implements them. It does not falsely advertise either
capability. `Unwrap() http.ResponseWriter` lets `http.ResponseController`
reach capabilities on the underlying writer. The tests exercise flush and
hijack against a real HTTP server.

After a successful hijack, the HTTP server no longer owns the connection and
the application can exchange raw protocol data for an arbitrary lifetime. The
helper excludes that request from every StatLite HTTP counter and from total
request duration, even if a header was written first. WebSockets, raw protocol
upgrades, and other hijacked connections are outside the certified metrics
boundary.

Prefer omission over inaccurate metrics for behavior outside the normal
request/response path. The helper preserves application behavior where
practical, but does not attempt to become a general `ResponseWriter`
compatibility layer.

The copyable helper does not attempt to mirror every optional interface.
Direct type assertions for other interfaces, including `http.Pusher` and
`io.ReaderFrom`, are not guaranteed to survive the wrapper. Prefer
`http.ResponseController` where it offers the required operation. The helper
does not buffer request or response bodies.

## Configure and protect the scrape

Add the target to [your StatLite configuration](../../configuration.md).

```yaml
targets:
  - name: go-net-http-demo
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

Run `go run .` from the [demo directory](../../../examples/go-net-http-demo/).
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

![StatLite dashboard showing Go net/http requests, HTTP errors, average latency, allocated Go heap, and estimated CPU](../../images/go-net-http-dashboard.webp)

- **Status cards** show the application's reported status, process start time,
  detected restarts, and scrape health. The demo leaves database health
  unreported.
- **Requests and HTTP errors** show counts between usable polls. Exact 404s
  are included in 4xx.
- **Average latency** divides the interval change in cumulative handler
  duration by the request delta. An interval with zero requests has no value.
- **Process runtime** shows allocated Go heap from `runtime.MemStats.Alloc`
  and approximate CPU from Go application and garbage-collection runtime
  counters. The heap value includes allocated objects awaiting collection. OS RSS measures
  resident process memory. A CPU reading of 0.10 cores represents 10% of one logical CPU.

See the [dashboard guide](../../dashboard.md) for time ranges and counter deltas.

## Instrumentation overhead

The helper uses only the Go standard library and keeps five cumulative HTTP
values and fixed-size process state. In these trials it added about 0.7–0.8 MiB
of idle process RSS and 796 KiB to the stripped Linux executable. The
executable increase includes linked standard-library JSON code.

| Configuration | Idle RSS | Loaded RSS | Application CPU |
| --- | ---: | ---: | ---: |
| Baseline | 6.21 MiB | 10.72–10.82 MiB | 13.47–13.49 s |
| Metrics v1 without scraping | 6.94–6.96 MiB | 11.00–11.20 MiB | 13.71–13.97 s |
| Metrics v1 with 30-second polling | 6.96–6.97 MiB | 11.32–11.35 MiB | 12.91–13.36 s |

Loaded RSS stayed within 0.7 MiB of baseline. The CPU readings varied across
configurations, with no consistent material increase across these runs.

> Go 1.27.4 on a single-vCPU, 512 MiB Linux VM. Two order-reversed trials
> per configuration sent 192,000 mixed requests over about 65 seconds with four
> clients. RSS values are ranges of per-trial medians. CPU measures the
> application process only.

## Deployment limits

Each target should poll one stable application process. Concurrent requests
share one recorder. Independent processes have separate counters and start
identities, so a load-balanced scrape URL can produce misleading deltas and
apparent restarts. Keep dependency checks outside the scrape and use a cached,
authoritative status when reporting database health.

## References

- [Runnable Go net/http demo](../../../examples/go-net-http-demo/)
- [StatLite Metrics v1 specification](../../statlite-metrics-v1.md)
- [Why StatLite Metrics?](../../monitoring-options.md#why-statlite-metrics)
- [Integration guide index](../)
- [StatLite configuration](../../configuration.md)
- [Go net/http package](https://pkg.go.dev/net/http)
