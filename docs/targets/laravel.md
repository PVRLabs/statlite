# Laravel metrics

Use Saimaz Laravel Prometheus 2.3.0 with PromPHP 2.15.1 and APCu. The
certified setup used Laravel 13.45.0 and two PHP-FPM 8.4.28 workers under
one master on Linux amd64, with APCu 5.1.24. Point each target at one
master's workers.

Before enabling the exporter, check `extension_loaded('apcu') &&
apcu_enabled()` through a temporary restricted PHP route served by the
actual FPM pool. Remove the route after checking. CLI PHP can use different
settings. Install the package and let Laravel discover its provider.

```sh
composer require saimaz/laravel-prometheus:2.3.0 promphp/prometheus_client_php:2.15.1
```

```dotenv
PROMETHEUS_ENABLED=true
PROMETHEUS_STORAGE=apc
PROMETHEUS_NAMESPACE=my_app
PROMETHEUS_ALLOWED_IPS=127.0.0.1
```

Use the actual scraper IP and keep the metrics route private. Retain its
exclusion in the exporter configuration. Refresh Laravel's configuration
cache through your deployment process. Send a known application request and
an unmatched request, then check that `my_app_http_requests_total` contains
the expected status labels. Repeated scrapes should leave the counts unchanged.

```sh
statlite inspect --type laravel --prometheus-namespace my_app http://localhost:8000/metrics
```

Add this entry to `targets` in your [StatLite configuration](../configuration.md).

```yaml
targets:
  - name: laravel-app
    type: laravel
    url: http://localhost:8000/metrics
    prometheus_namespace: my_app
```

## Read the dashboard

![StatLite dashboard showing Laravel request counts, HTTP errors, and average latency](../images/laravel-dashboard.webp)

The example shows a burst of HTTP 404 and 500 responses and a period of
elevated average latency from a Laravel app served by PHP-FPM.

StatLite reads completed application responses by route, method, and exact
status. It reports requests, exact 404, grouped 4xx and 5xx, and average
latency when the paired duration population is consistent. It accepts up to
256 selected request tuples. Use route names or templates to bound labels.
PHP runtime metrics are outside this profile.

A failed scrape, registry loss, or newly observed positive tuple can
invalidate an interval. The first 500 on a warm route may establish a new
baseline and be omitted from Attention. Detection can be delayed until a
later error is counted in a valid interval, and an isolated first 500 may
never contribute to Attention. An APCu reset
whose counters catch up between polls can escape detection.

If requests or scrapes start returning 500, check the FPM and Laravel logs,
APCu settings, and APCu capacity in the serving pool. For rollback set
`PROMETHEUS_ENABLED=false`, refresh the configuration cache, and remove the
StatLite target. After restoring APCu, send traffic and repeat inspection.
StatLite establishes a fresh baseline after the gap.

[Caddy](caddy.md#php-fpm-and-frankenphp-classic) and [Traefik](traefik.md) measure responses at the
proxy, including errors generated there. The native target observes Laravel
responses.
