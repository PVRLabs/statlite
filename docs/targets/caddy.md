# Caddy HTTP monitoring

StatLite uses Caddy’s built-in per-host metrics to show requests, HTTP errors,
and average response time. A Caddy target monitors one hostname on one Caddy
server. No application instrumentation is required, and the backend language
does not matter. Use a named site served by a direct reverse proxy, a static
file server, or one of the PHP setups below.

## Quick start on the same VPS

Caddy allows one global options block. If your Caddyfile already has one, add
`metrics { per_host }` inside it. A new file can start with:

```caddyfile
{
    metrics {
        per_host
    }
}

app.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

Use an ordinary HTTPS hostname with DNS and normal HTTP/HTTPS ports configured
for Caddy. Keep the default writable admin listener on loopback. Send one
request, for example `curl https://app.example.com/`, then copy `host` from the
metrics scrape before writing the StatLite target. `app.example.com` is correct
only when the emitted label is exactly that value:

```bash
curl -fsS http://127.0.0.1:2019/metrics | grep caddy_http_request_duration_seconds_count
```

Use that label in your [StatLite configuration](../configuration.md):

```yaml
targets:
  - name: app-via-caddy
    type: caddy
    url: http://127.0.0.1:2019/metrics
    host: app.example.com
```

Keep production polling at 30 seconds or longer. Collection reports
`caddy_http_not_observed` until Caddy exposes metrics for matching HTTP
traffic. Missing metrics leave the request count unknown. Send traffic to the
site and wait for two successful polls. The first establishes a baseline.
Later polls show traffic between consecutive successful polls.

## Target configuration

Caddy targets require manual configuration under `targets`. They do not
support `statlite inspect` or accept application health, Spring-specific,
or host-resource options. Optional fields are commented out in this example.

```yaml
targets:
  - name: app-via-caddy
    type: caddy
    url: http://127.0.0.1:2019/metrics
    host: app.example.com
    # server: website
    # auth:
    #   type: basic
    #   username: statlite
    #   password: "replace-with-your-password"
```

| Field | Required | Purpose |
| --- | --- | --- |
| `name` | Yes | Unique target name shown in StatLite. |
| `type` | Yes | Set to `caddy`. |
| `url` | Yes | Exact HTTP or HTTPS metrics endpoint. Keep credentials out of the URL. |
| `host` | Yes | Match the emitted `host` label exactly. It is normally lowercase. Include any port Caddy emits. Port handling varies by Caddy version. |
| `server` | No | Exact, case-sensitive `server` label. Use it when several servers emit the same host label. Provide a nonempty value without leading or trailing whitespace or control characters. |
| `auth` | No | Basic Auth credentials for the metrics endpoint. Use HTTPS if credentials cross a network. |
| `auth.type` | With `auth` | Set to `basic`. |
| `auth.username` | With `auth` | Basic Auth username, without a colon. |
| `auth.password` | With `auth` | Basic Auth password. |

If several targets share an endpoint and host, each must set a different
`server`; a host-only target cannot share that endpoint and host with another
target.
Endpoint aliases are not discovered.

## Monitoring the same hostname on multiple ports

Available since: v0.11.1-dev

Older StatLite builds may silently ignore `server` and use host-only selection.

If Caddy exposes the same `host` label on multiple HTTP servers, set `server`
to select one. Name the servers explicitly in the global Caddyfile options so
the labels stay stable when the configuration changes. Automatically generated
names such as `srv0` can change.

```caddyfile
{
    metrics {
        per_host
    }

    servers :443 {
        name website
    }

    servers :8448 {
        name federation
    }
}
```

Generate traffic on each listener and copy the exact, case-sensitive `host`
and `server` labels from Caddy’s metrics endpoint. Listener addresses alone
cannot tell you which labels Caddy emits.

```yaml
targets:
  - name: website
    type: caddy
    url: http://127.0.0.1:2019/metrics
    host: mywebsite.com
    server: website
```

To monitor the second listener as well, add a target with a different
`name` and set its `server` to `federation`. Copy that listener’s emitted
`host` label into the new target, including any port. The label can vary
with the Caddy version and the request’s `Host` header.

## PHP-FPM and FrankenPHP classic

The same `caddy` target can monitor a named PHP site without a PHP metrics
exporter. Enable the global `metrics { per_host }` option from the same-VPS
example and use one of these site blocks.

For PHP-FPM, configure Caddy to reach the serving pool’s socket. This setup
was tested with Caddy 2.11.4 and PHP-FPM 8.4.28.

```caddyfile
app.test {
    tls internal
    root * /app/public
    php_fastcgi unix//work/fpm.sock
}
```

For FrankenPHP in classic mode, use this site block. The tested FrankenPHP
1.12.7 build embeds Caddy 2.11.4 and PHP 8.4.26.

```caddyfile
app.test {
    tls internal
    root * /app/public
    php_server
}
```

Use the actual document root and, for PHP-FPM, the socket path accessible to
Caddy. For local HTTPS testing, resolve `app.test` to the Caddy host and trust
its internal CA in the test client. With a public hostname and normal Caddy
HTTPS setup, use that hostname instead of `app.test` and omit `tls internal`.
FrankenPHP compatibility was verified for this classic-mode build. Worker
mode and builds with other embedded Caddy versions are outside the tested
configuration.

Follow the quick start to find the emitted host label and configure the target.
Caddy’s charts include PHP responses and errors generated by Caddy, such as a
502 when PHP-FPM is unreachable. Latency includes the time Caddy spends
waiting on FastCGI or the embedded PHP handler. For application-level HTTP
metrics, use the [Laravel](laravel.md) or [Symfony](symfony.md) target.

## Private Docker network

Use a dedicated read-only metrics listener instead of opening the writable admin
listener for scraping. Merge `metrics { per_host }` into the existing global
options block, as in the same-VPS setup. A new file can use:

```caddyfile
{
    metrics {
        per_host
    }
}

app.example.com {
    reverse_proxy app:8080
}

http://:9180 {
    metrics /metrics
}
```

Place Caddy and StatLite on a shared private Docker network. Set
`url: http://caddy:9180/metrics` and keep `host: app.example.com`. Do not publish
9180 publicly. If StatLite runs on the host, publish only
`127.0.0.1:9180:9180` and use `http://127.0.0.1:9180/metrics`. Publish the site's
normal HTTP/HTTPS ports as usual. The metrics listener adds no exporter or
service. Both its scrapes and admin metrics traffic are excluded from application
request charts, as are automatic HTTP-to-HTTPS redirects.

## Static Vue and Nuxt sites

Serve Vue/Vite or generated Nuxt output directly with Caddy’s `root` and
`file_server` directives, then use the same per-host metrics and target
configuration. See the [Vue/Nuxt static hosting guide](../integrate/node/vue-nuxt.md#monitor-a-static-vue-or-nuxt-site).

## Reading the dashboard

![StatLite dashboard showing Caddy request counts, HTTP errors, and average response time](../images/caddy-dashboard.webp)

**UP means StatLite can scrape Caddy’s metrics.** A failing backend can still
produce a Caddy-generated 502 while the target stays UP. DOWN indicates
unavailable collection. The target provides no application or dependency
health, start time, restart, or resource metrics.

The charts reflect traffic and latency as observed at Caddy, including time
spent proxying requests. Background jobs and traffic that bypasses Caddy are
outside the scope of the charts. StatLite uses HTTP status codes and does not
inspect response bodies, so application errors returned with HTTP 200 appear
as successful responses.

## Metric mappings

StatLite reads the `caddy_http_request_duration_seconds` family for the
selected host and server with `handler="subroute"`. It pairs count and sum
samples by their full label set before totaling them.

| Caddy sample | StatLite counter |
| --- | --- |
| `_count` across all selected statuses | `http_requests_total` |
| `_count` for 404 | `http_404_total` |
| `_count` for 400–499, including 404 | `http_4xx_total` |
| `_count` for 500–599, including proxy-generated 502s | `http_5xx_total` |
| Paired `_sum` in seconds | `http_request_time_total_seconds` |

Average response time is the increase in total request duration divided by
the increase in request count, displayed in milliseconds. StatLite collects
these counters without histogram buckets or other request families. Charts
offer no percentiles or breakdowns by route, method, or individual status
code. Long-range chart sampling can hide brief bursts. See [metric semantics](../metrics.md).

## Counter continuity

Caddy reports cumulative counters. The first usable poll establishes a
baseline. StatLite starts a fresh baseline when a counter decreases, a
previously seen label tuple disappears, the observed server changes, or
collection recovers after a scrape or storage failure. A gap across a
baseline change contributes no traffic delta and does not count as an
application restart. New complete method/status pairs can join an existing
baseline. A reset that catches up to the previous values between polls can
go undetected.

Once a baseline is established, a successful poll with unchanged counters
shows zero requests and unavailable average latency.

## Diagnostics and collection limits

- `caddy_http_not_observed` means the scrape has no matching traffic
  metrics. Generate traffic and verify `per_host` and the exact `host` and
  `server` labels. The event includes the configured server when present.
- `metrics_fetch_failed` covers endpoint access, scrape parsing, and invalid
  samples, including missing labels, invalid values, duplicate tuples, or
  exceeding the tuple cap. If the event names conflicting servers, set
  `server` as shown in the [multi-server recipe](#monitoring-the-same-hostname-on-multiple-ports).
- `caddy_population_invalid` means count/sum pairs are incomplete or their
  aggregate totals are invalid. The selected population is unavailable for
  that poll.

Each target accepts up to 256 distinct selected label tuples and collects from
one server. It cannot distinguish traffic with identical labels or aggregate
across servers. Use a named site with direct routing. Wildcard or on-demand
TLS, catch-all sites, path-separated applications, and mixed static/API
routing are outside the supported configuration.

## Tested versions

Caddy **2.11.4** and **2.11.9** (manual smoke test for 2.11.9).
