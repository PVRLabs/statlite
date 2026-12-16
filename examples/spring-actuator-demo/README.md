# spring-actuator-demo

Minimal Spring Boot application for testing StatLite dashboards and collectors with Actuator and Micrometer metrics.

See the [Spring target reference](../../docs/targets/spring.md)
for configuration and collection semantics.

## Run with Docker Compose

The first build downloads container images and Maven dependencies and may
take several minutes. From this directory, with Docker Engine 28 or newer and
Docker Compose, run:

```bash
docker compose up --build -d
docker compose wait traffic
docker compose logs traffic
```

The traffic service waits for StatLite to record a Spring HTTP baseline, runs
the existing 40-request traffic recipe, and exits. Open
<http://127.0.0.1:9090>, select `spring-demo`, and allow another polling
interval for the request and error charts to update. Only StatLite publishes
a host port, on loopback. It polls `app:8080` over the default Compose
network.

Once request and error activity appears in the dashboard, recreate only the
StatLite container:

```bash
docker compose up -d --no-deps --force-recreate statlite
```

Reload the dashboard once StatLite starts, select `spring-demo`, and confirm
that the recorded activity is still visible.

For another batch, run `docker compose run --rm --no-deps traffic`. Stop the
demo with `docker compose down` to keep the SQLite history. Use
`docker compose down --volumes` only to delete it.

See [Docker deployment](../../docs/docker.md#deploy-alongside-an-application-with-compose)
for attaching StatLite to your own application. The native demo follows below.

## Requirements

- Java 21
- Maven
- `curl`

## Start the application

From this directory:

```bash
mvn spring-boot:run
```

## Verify health

```bash
curl -s http://127.0.0.1:8080/actuator/health
```

## Inspect metrics

```bash
curl -s http://127.0.0.1:8080/actuator/metrics
curl -s http://127.0.0.1:8080/actuator/metrics/http.server.requests
curl -s "http://127.0.0.1:8080/actuator/metrics/jvm.memory.used?tag=area:heap"
curl -s http://127.0.0.1:8080/actuator/metrics/process.cpu.usage
curl -s http://127.0.0.1:8080/actuator/metrics/process.start.time
```

## Generate traffic

```bash
./generate-traffic.sh
```

The script is the canonical traffic recipe for exercising the demo: it
generates 40 requests with successful requests, database requests, slow
requests, HTTP 400 responses, HTTP 404 responses, and HTTP 500 responses. It
prints the observed counts and exits nonzero if any request returns an
unexpected status or fails.

## Dashboard preview

After the app is running and traffic has been generated, StatLite should look similar to this:

![StatLite dashboard after traffic](dashboard-example.jpg)

## Test with StatLite

Start the Spring Boot application first:

```bash
mvn spring-boot:run
```

Then, from a terminal where the `statlite` binary is available, start StatLite with the example config in this directory:

```bash
statlite --config ./statlite.yaml
```

Open the dashboard:

```text
http://127.0.0.1:9090
```

Then generate traffic:

```bash
./generate-traffic.sh
```

StatLite polls every 10 seconds so this local demo updates quickly. Use a
30-second or longer interval for production. You may need to wait until the
next polling cycle before the charts update.

The dashboard should show:

- application health
- database health
- successful and failed polling attempts
- HTTP request counts
- `400`, `404`, and `500` activity
- average request latency
- JVM heap usage
- process CPU usage, when available
- process start time
- restart detection after the Spring Boot process is restarted

Memory is current JVM heap used. It is runtime-managed application memory, not
process RSS, container memory, or the configured maximum heap size.

## Restart test

1. Start the Spring Boot application.
2. Start StatLite with `statlite.yaml`.
3. Run `generate-traffic.sh`.
4. Wait for at least one successful StatLite poll.
5. Stop the Spring Boot application.
6. Start the Spring Boot application again.
7. Wait for the next successful StatLite poll.
8. Confirm that StatLite records the restart and does not display negative request-counter deltas.

Do not implement restart detection in the Spring Boot app. It only needs to expose the standard `process.start.time` metric.

## Cleanup

Remove the local StatLite database files with:

```bash
rm -f \
  statlite-spring-demo.sqlite \
  statlite-spring-demo.sqlite-shm \
  statlite-spring-demo.sqlite-wal
```

## Run tests

```bash
mvn test
```

## Security note

- When run natively, the app binds to `127.0.0.1`. With Compose, it binds to
  `0.0.0.0` inside the container so StatLite can reach it over the Compose
  network. Its port stays unpublished on the host.
- Actuator endpoints are intentionally unauthenticated for local testing.
- This configuration is not intended to be exposed publicly.
- Production deployments should use authentication and network restrictions.
