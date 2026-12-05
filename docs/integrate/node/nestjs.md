# Monitor NestJS with StatLite

Start with NestJS's default Express adapter. If your app uses Fastify,
register its exporter instead. Both recipes expose Prometheus metrics on
`GET /metrics`. StatLite scrapes the endpoint directly using its existing
Express or Fastify target.

The verified setup uses StatLite v0.9.1, NestJS 11.1.11, and Node.js 25.9.0
on Linux. Use one Node.js process per target. Point each target at the metrics URL for one specific process.

## Express adapter

Install the exporter and Prometheus client in your NestJS application.

```sh
npm install express-prom-bundle@8.0.0 prom-client@15.1.3
```

Add the middleware in `main.ts`, after creating the application and before
`app.init()` or `app.listen()`. Keep the default histogram labels so the
Express collector can read it.

```ts
import { NestFactory } from '@nestjs/core';
import promBundle = require('express-prom-bundle');
import { AppModule } from './app.module';

async function bootstrap() {
  const app = await NestFactory.create(AppModule);
  app.use(promBundle({ promClient: { collectDefaultMetrics: {} } }));
  await app.listen(3000);
}

void bootstrap();
```

The middleware counts completed HTTP responses, including unmatched routes,
and excludes its own scrape endpoint. The process option enables CPU, V8
heap, and process start time. See the [Express target guide](../../targets/express.md).

## Fastify adapter

For a NestJS 11.1.11 application, install the matching Fastify adapter
alongside the exporter and Prometheus client. If you already use Fastify,
keep the adapter version aligned with your other NestJS packages.

```sh
npm install @nestjs/platform-fastify@11.1.11 fastify-metrics@12.1.0 prom-client@15.1.3
```

Register the plugin before `app.init()` or `app.listen()`. The route option
ensures unmatched 404s contribute to the request, exact 404, and 4xx counts.

```ts
import { NestFactory } from '@nestjs/core';
import { FastifyAdapter, NestFastifyApplication } from '@nestjs/platform-fastify';
import { AppModule } from './app.module';

async function bootstrap() {
  const app = await NestFactory.create<NestFastifyApplication>(AppModule, new FastifyAdapter());
  await app.register(require('fastify-metrics'), {
    routeMetrics: { registeredRoutesOnly: false },
  });
  await app.listen(3000);
}

void bootstrap();
```

Use the direct scrape URL. StatLite excludes the Fastify scrape route based
on the URL path. The CommonJS loader in this example avoids a TypeScript
type conflict when npm resolves separate Fastify copies for Nest and the
exporter. See the [Fastify target guide](../../targets/fastify.md).

## Inspect and configure StatLite

Send a request to an existing application route and to an unmatched route,
then verify the metrics endpoint. Use the inspect command for your adapter.

```sh
curl -i http://127.0.0.1:3000/no-such-route
curl -fsS http://127.0.0.1:3000/metrics
statlite inspect --type express http://127.0.0.1:3000/metrics
# For a Fastify app
statlite inspect --type fastify http://127.0.0.1:3000/metrics
```

Add this target to [`statlite.yaml`](../../configuration.md). Use
`type: fastify` for the Fastify recipe. Keep the metrics endpoint on a trusted
network or restrict access at the proxy.

```yaml
targets:
  - name: nestjs-app
    type: express
    url: http://127.0.0.1:3000/metrics
```

You can also add `--create-config ./statlite.yaml` to the inspect command to
generate a new configuration. Start StatLite and open the dashboard.

The tested `@willsoto/nestjs-prometheus` 6.1.0 default setup exposes process
metrics. The adapter exporters supply the HTTP duration histogram required
for request totals, errors, and latency.

## Read the dashboard

![StatLite dashboard for a NestJS Express workload showing requests, HTTP errors, average response time, V8 heap, process CPU, and a detected restart](../../images/nestjs-dashboard.webp)

The screenshot shows a single NestJS process using the Express recipe. Both
adapters provide request totals, exact 404s, 4xx and 5xx totals, average
latency, process CPU, V8 heap used, and process restart detection. The 4xx
total includes 404s. UP reflects successful metrics collection. The dashboard
uses the underlying Express or Fastify target type.
