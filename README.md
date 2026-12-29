<h1>
  <img src="internal/dashboard/static/statlite-icon.png" alt="" width="40" height="40" align="absmiddle">
  StatLite
</h1>

[![GitHub release](https://img.shields.io/github/v/release/PVRLabs/statlite)](https://github.com/PVRLabs/statlite/releases)
[![CI](https://github.com/PVRLabs/statlite/actions/workflows/test.yml/badge.svg)](https://github.com/PVRLabs/statlite/actions/workflows/test.yml)
[![License](https://img.shields.io/github/license/PVRLabs/statlite)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/PVRLabs/statlite?label=Go&logo=go&logoColor=white)](go.mod)

StatLite provides lightweight, self-hosted monitoring for Spring Boot, Node.js,
Python, PHP, and Rust applications running on VPSs and small servers.
One Go binary polls supported metrics endpoints, stores metrics locally in
SQLite, and provides built-in historical charts without requiring Prometheus
or Grafana.

🌐 [Website](https://pvrlabs.xyz/statlite) · 👀 [Interactive demo](https://pvrlabs.xyz/statlite/demo.html)

<p align="center">
  <img src="docs/images/dashboard.webp" alt="StatLite dashboard showing 24 hours of traffic and errors for payments-springboot">
  <br><sub>Main application dashboard for the Spring target.</sub>
</p>

StatLite supports Spring Boot Actuator, native integrations for selected
Node.js, Python, PHP, and Rust frameworks, and HTTP traffic monitoring through
Caddy and Traefik. See the [supported integrations matrix](docs/integrations.md#support-matrix).

[StatLite Metrics v1](docs/statlite-metrics-v1.md) is a fully supported alternative
for applications that expose their own metrics endpoint.
It collects traffic, latency, CPU, memory, optional application health, and
optional host metrics. Metrics and history stay on your server, without
continuously sending application metrics to a third-party monitoring SaaS.

The dashboard highlights elevated server error rates even while an application
reports UP. See the [Attention guide](docs/attention.md).

StatLite is built for resource-constrained servers.

- **Memory** is approximately 15 MiB at idle in [measured deployments](docs/low-resource-monitoring.md).
- **Disk** is approximately 1.2 GiB for five applications at the default
  30-second polling interval and 90-day retention. See the
  [disk space guide](docs/disk-usage.md) for other configurations.

Learn how to set up [lightweight Spring Boot monitoring without Prometheus and Grafana](https://pvrlabs.xyz/articles/lightweight-spring-boot-monitoring.html).

StatLite focuses on predefined application and host metrics with built-in
charts. See [monitoring options](docs/monitoring-options.md) for capabilities,
limitations, and tradeoffs.

## Install

Install the latest release on macOS or Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/PVRLabs/statlite/main/install.sh | sh
```

Follow any PATH instructions printed by the installer.

Or install with Homebrew:

```bash
brew install pvrlabs/tap/statlite
```

For Windows, see the [Windows guide](docs/windows.md).

See [Installation](docs/install.md) for supported platforms, custom install
locations, source builds, and server-wide Linux setup.

## Try it

On macOS or Linux, curl and Homebrew install only the binary. First save the
[self-monitoring configuration](docs/configuration.md#statlite-self-monitoring)
as `statlite.yaml` in your current directory, then run:

```bash
statlite
```

Open <http://127.0.0.1:9090>. This configuration monitors StatLite itself;
allow a few polling intervals for history to appear.

## Try with Docker

Run StatLite using the official Docker image (`linux/amd64` and `linux/arm64`):

```bash
docker run --rm \
  -p 127.0.0.1:9090:9090 \
  ghcr.io/pvrlabs/statlite:latest
```

Open <http://127.0.0.1:9090>. This monitors StatLite itself; history is discarded
when the container is removed.

[Run the Spring Boot Compose demo](examples/spring-actuator-demo/#run-with-docker-compose)
or [add StatLite to your application stack](docs/docker.md#deploy-alongside-an-application-with-compose)
with persistent SQLite storage. For a native Linux service, see
[systemd deployment](docs/systemd.md). For VPS dashboard access, see
[Security and Remote Access](docs/security.md).

## Configure an application

If StatLite is already running, press Ctrl+C before continuing.

With the native executable, inspect a running Spring Boot application with
Actuator health and metrics exposed (see the [Spring Boot quickstart](docs/quickstart-spring.md)):

```bash
statlite inspect 'http://localhost:8080' --create-config ./spring.yaml
statlite --config ./spring.yaml
```

Open <http://127.0.0.1:9090>. Send some requests to your application and allow a
few polling intervals to see traffic, latency, and JVM memory.

For other frameworks, existing configurations, and manual setup, see
[Configuration](docs/configuration.md) and
[Supported integrations](docs/integrations.md).

**Security:** The demo and generated configurations bind to localhost, so the
dashboard is unreachable directly through external network interfaces. To view a
dashboard running on a VPS, connect through an SSH tunnel and open it in your
local browser. SSH authenticates the connection, so you can use your existing
SSH login and keep the dashboard port private. See
[Security and Remote Access](docs/security.md) for details and alternatives.

For proxy-level HTTP monitoring, select one [Caddy host](docs/targets/caddy.md)
or one [Traefik service](docs/targets/traefik.md).

## Alerts and automation

Get notified when collection fails, an app reports unhealthy, or its HTTP
5xx rate exceeds your threshold. The [API automation examples](examples/api-automation/)
also check host resources and sustained CPU usage.

Start with [ntfy](examples/api-automation/ntfy.md), use
[Telegram](examples/api-automation/telegram.md), or
[build your own notification integration](examples/api-automation/custom-notifiers.md).
Your [cron job or systemd
timer](examples/api-automation/alerts.md) runs external scripts that query
StatLite and send alerts and recoveries. StatLite itself does neither
scheduling nor notification delivery. For targets without usable HTTP metrics,
set `CHECK_HTTP_5XX=false` in the [launcher configuration](examples/api-automation/alerts.md#configure-the-checks)
to avoid recurring UNKNOWN results and failed jobs.

You can also [ask an AI agent to review the 24-Hour Overview](docs/overview.md#using-the-overview-with-agents-and-automation)
and flag incidents or monitoring gaps across your applications.

## Supported metric sources

StatLite collects application health, traffic, latency, CPU, and memory metrics,
depending on the integration.

- **[Spring Boot](docs/targets/spring.md)** provides application metrics and
  health through Actuator. It supports Actuator JSON and Micrometer Prometheus.
- **Node.js** has native targets for [Express](docs/targets/express.md),
  [Fastify](docs/targets/fastify.md), and [Hono](docs/targets/hono.md).
  [NestJS](docs/integrate/node/nestjs.md) uses the Express or Fastify target.
- **Python** has native targets for [FastAPI](docs/targets/fastapi.md),
  [Django](docs/targets/django.md), and [Flask](docs/targets/flask.md).
- **PHP** has native [Laravel](docs/targets/laravel.md) and [Symfony](docs/targets/symfony.md) targets for PHP-FPM with APCu.
- **Rust** has native [Axum](docs/targets/axum.md) and [Actix Web](docs/targets/actix.md) targets, with optional Linux process metrics.
- **Other Java frameworks** include native Micrometer targets for
  [Quarkus](docs/targets/quarkus.md) and [Micronaut](docs/targets/micronaut.md).
- **Reverse proxies** have native targets for [Caddy](docs/targets/caddy.md) and
  [Traefik](docs/targets/traefik.md) to monitor HTTP traffic and latency.
- **[StatLite Metrics v1](docs/statlite-metrics-v1.md)** lets applications in
  any language expose a small JSON endpoint using application-owned
  instrumentation. Recipes cover [AdonisJS](docs/integrate/node/adonisjs.md),
  [Next.js](docs/integrate/node/nextjs.md),
  [Vue/Nuxt](docs/integrate/node/vue-nuxt.md),
  [TanStack Start](docs/integrate/node/tanstack-start.md),
  [SvelteKit](docs/integrate/node/sveltekit.md),
  [Java](docs/integrate/java/), [Go](docs/integrate/go/),
  [Rust](docs/integrate/rust/), and other frameworks.

StatLite and its integration helpers send no telemetry to external collection
services. StatLite polls your configured endpoints, and metrics remain under
your control.

See [Supported integrations](docs/integrations.md) for native target details
and the [integration index](docs/integrate/) for available recipes.

## Documentation

- [Installation](docs/install.md)
- [Windows guide](docs/windows.md)
- [Configuration](docs/configuration.md)
- [Supported integrations](docs/integrations.md)
- [Application integration guides](docs/integrate/)
- [External API v1](docs/api.md)
- [Documentation index](docs/README.md)

## Contributors

Thanks to everyone who has contributed to StatLite! [View all contributors](https://github.com/PVRLabs/statlite/graphs/contributors).

## License

MIT
