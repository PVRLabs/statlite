# Symfony metrics

Use Artprima Prometheus Metrics Bundle 1.22.1 with Symfony 7.4, its YAML
component, PromPHP 2.15.1, and APCu. The certified Linux amd64 deployment
used PHP-FPM 8.4.28 and APCu 5.1.24, with two workers under one master.

Before enabling the bundle, check `extension_loaded('apcu') &&
apcu_enabled()` through a temporary restricted route in the serving FPM pool.
Remove the route after checking.

```sh
composer require artprima/prometheus-metrics-bundle:1.22.1 promphp/prometheus_client_php:2.15.1 symfony/yaml
```

Register `Artprima\PrometheusMetricsBundle\ArtprimaPrometheusMetricsBundle`
in `config/bundles.php` if installation did not register it. Configure the
bundle in `config/packages/artprima_prometheus_metrics.yaml`.

```yaml
artprima_prometheus_metrics:
  namespace: my_app
  ignored_routes: [metrics]
  storage:
    type: apcu
```

Register the private scrape route in `config/routes.yaml`.

```yaml
metrics:
  path: /metrics
  controller: Artprima\PrometheusMetricsBundle\Controller\MetricsController::prometheus
```

Refresh the Symfony cache through your deployment process. Send a known
application request and an unmatched request. Confirm the exporter exposes
`my_app_request_durations_histogram_seconds_count` with `action="all"` and
that repeated scrapes leave the counts unchanged.

```sh
statlite inspect --type symfony --prometheus-namespace my_app http://localhost:8000/metrics
```

Add this entry to `targets` in your [StatLite configuration](../configuration.md).

```yaml
targets:
  - name: symfony-app
    type: symfony
    url: http://localhost:8000/metrics
    prometheus_namespace: my_app
```

## Read the dashboard

![StatLite dashboard showing Symfony request counts, grouped HTTP errors, and average latency](../images/symfony-dashboard.webp)

The example shows a traffic surge, a period of elevated average latency, and
a burst of grouped 4xx and 5xx responses from a Symfony app served by PHP-FPM.

StatLite uses the aggregate response histogram for requests and average
latency, including unmatched routes, and the aggregate counters for grouped
4xx and 5xx. Artprima excludes OPTIONS. The profile omits exact 404 and PHP
runtime metrics. A partial scrape or a newly positive grouped counter
invalidates the interval. The first aggregate 5xx observation may be omitted
from Attention. Detection can be delayed until a later error is counted in
a valid interval, and an isolated first 500 may never contribute to Attention.
An APCu reset whose counters catch
up between polls can escape detection.

If the route returns errors or only `php_info`, check the Symfony and FPM
logs, APCu availability and capacity, the route, and the configured namespace.
For rollback remove the scrape route and bundle configuration, disable the
bundle, rebuild the Symfony cache, and remove the StatLite target. After
restoring the exporter, send traffic and repeat inspection to establish a
fresh baseline.

[Caddy](caddy.md#php-fpm-and-frankenphp-classic) and [Traefik](traefik.md) measure responses at the
proxy, including errors generated there. The native target observes Symfony
responses.
