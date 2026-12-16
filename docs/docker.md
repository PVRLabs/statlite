# Docker

## Container images

[GHCR](https://github.com/PVRLabs/statlite/pkgs/container/statlite) provides
`latest` and versioned images for `linux/amd64` and `linux/arm64`. Versioned
tags omit the `v` prefix.

Images are also mirrored to [Docker Hub](https://hub.docker.com/r/pvrlabs/statlite).

<a name="run-the-demo"></a>

## Run a disposable self-monitoring demo

```bash
docker run --rm \
  -p 127.0.0.1:9090:9090 \
  ghcr.io/pvrlabs/statlite:latest
```

Open <http://127.0.0.1:9090>. The image includes a default configuration that
monitors StatLite itself through `statlite-metrics`; no configuration file is
required.

> [!NOTE]
> The bundled configuration polls every 30 seconds; allow a few polls for
> charts to populate.

The container stores SQLite data at `/data/statlite.sqlite`. Data is ephemeral
unless `/data` is mounted to persistent storage. See
[Add StatLite to an existing Compose stack](#add-statlite-to-an-existing-compose-stack).

## Run the Spring Boot Compose demo

The [runnable example](../examples/spring-actuator-demo/#run-with-docker-compose)
builds the existing Spring Boot Actuator demo, starts StatLite, and generates
traffic after StatLite records an HTTP baseline. All three services use the
default Compose network. Only the dashboard is published, on loopback.

<a name="deploy-alongside-an-application-with-compose"></a>

## Add StatLite to an existing Compose stack

If your application already runs with Compose, add StatLite to the same
`compose.yaml`. Merge the `statlite` service and `statlite-data` volume into
your existing top-level `services` and `volumes` sections. Add `volumes` if
your file does not already have one.

```yaml
services:
  statlite:
    image: ghcr.io/pvrlabs/statlite:latest
    restart: unless-stopped
    ports:
      - "127.0.0.1:9090:9090"
    volumes:
      - ./statlite.yaml:/etc/statlite/statlite.yaml:ro
      - statlite-data:/data

volumes:
  statlite-data:
```

If the application uses the default Compose network, StatLite joins it
automatically. If the application uses a custom network, list the same
network key under `services.statlite.networks`.

### Configure the application target

Save this as `statlite.yaml` alongside `compose.yaml`. This example assumes a
Spring Boot service named `app` with Actuator on container port 8080. Use the
application's Compose service name and internal container port in the target URL. The
metrics listener must be reachable on the shared network. The metrics port
can stay unpublished on the host. For other frameworks, see the
[supported integration matrix](integrations.md#support-matrix).

```yaml
server:
  listen: "0.0.0.0:9090"

storage:
  sqlite_path: "/data/statlite.sqlite"

polling:
  interval: "30s"

targets:
  - name: "app"
    type: "spring"
    url: "http://app:8080/actuator"
```

From the application project directory, with the application already
running, validate the file and start only the StatLite service:

```sh
docker compose config -q
docker compose up -d --no-deps statlite
```

The named volume preserves SQLite history when Compose recreates StatLite.
Keep the volume when taking the stack down. Follow the
[dashboard checks](#verify-collection) to confirm StatLite is collecting.

## Run StatLite as a separate Compose project

Use a separate project to manage StatLite independently on the same Docker
host. Start the application stack first. In the application project
directory, run `docker compose ps` and find the application container in the
`NAME` column. Replace `APP_CONTAINER` with that container name:

```sh
docker inspect APP_CONTAINER \
  --format '{{json .NetworkSettings.Networks}}'
```

The keys in the output are the Docker network names. Compose commonly names
its default network `<project>_default`. Project names and network names
can both be customized, so use the name reported by `docker inspect`.

In a separate directory on the same Docker host, save this as `compose.yaml`.
Replace `myapp_default` with the inspected network name.

```yaml
services:
  statlite:
    image: ghcr.io/pvrlabs/statlite:latest
    restart: unless-stopped
    ports:
      - "127.0.0.1:9090:9090"
    volumes:
      - ./statlite.yaml:/etc/statlite/statlite.yaml:ro
      - statlite-data:/data
    networks:
      - application

networks:
  application:
    external: true
    name: myapp_default

volumes:
  statlite-data:
```

Save the [StatLite configuration above](#configure-the-application-target)
as `statlite.yaml` next to the new Compose file. Set its target URL to the
application's service name, internal port, and metrics endpoint on the
shared network. From the StatLite directory:

```sh
docker compose config -q
docker compose up -d statlite
```

Follow the [dashboard checks](#verify-collection). StatLite's Compose
project does not manage the external network's lifecycle. Run
`docker compose down` from the StatLite directory before removing or
replacing that network. See
[Compose networking](https://docs.docker.com/compose/how-tos/networking/).

<a name="monitor-an-application"></a>

## Monitor an application on the Docker host

To poll your application, mount a config over `/etc/statlite/statlite.yaml`
and mount `/data` when you want to keep history.

Inside the container, `127.0.0.1` is StatLite. The published dashboard is
reachable when that config listens on `0.0.0.0:9090`. Keep the published port
on host loopback, as in the command below.

Point the target at `host.docker.internal` and the application port. Bind the
application on an address that interface can reach. A process listening only
on the host loopback is not reachable at that name. Docker Desktop resolves
`host.docker.internal`. On Linux, `--add-host` below provides the name.

```yaml
server:
  listen: "0.0.0.0:9090"

storage:
  sqlite_path: "/data/statlite.sqlite"

polling:
  interval: "30s"

targets:
  - name: "app"
    type: "spring"
    url: "http://host.docker.internal:8080/actuator"
```

Use the target type and metrics URL from the
[supported integration guide](integrations.md). For applications publishing
the StatLite Metrics v1 profile, use `type: statlite-metrics`. A file written on the host by
`statlite inspect --create-config` uses `127.0.0.1:9090` and
`./statlite.sqlite`. Before mounting that file, set `server.listen` to
`0.0.0.0:9090` and `storage.sqlite_path` to `/data/statlite.sqlite`, and point
the target URL at `host.docker.internal`.

```bash
docker run --rm \
  -p 127.0.0.1:9090:9090 \
  --add-host=host.docker.internal:host-gateway \
  -v "$PWD/statlite.yaml:/etc/statlite/statlite.yaml:ro" \
  -v statlite-data:/data \
  ghcr.io/pvrlabs/statlite:latest
```

With Compose on Linux, add the host mapping under `services.statlite` in
the Compose file that defines StatLite. If all monitored applications run
directly on the Docker host, no external application network is required.

```yaml
services:
  statlite:
    extra_hosts:
      - "host.docker.internal:host-gateway"
```

You can also add the self-monitoring target to this `targets` list. Its URL
remains `http://127.0.0.1:9090/statlite/metrics` because that address is
inside the container.

## Access and metrics

Use Docker Engine 28 or newer when relying on loopback-only port publishing.
The examples publish port 9090 only on host loopback. Publishing with
`-p 9090:9090` instead binds all host interfaces by default and can expose
StatLite directly to the network. For remote access and proxy networking, see
[Security and Remote Access](security.md#docker-deployments).

Containers on a shared network can reach StatLite directly. Limit network
membership to trusted services.

Container resource metrics describe the environment visible inside the
container, not the physical macOS host.

The image runs as the non-root `statlite` user and includes CA certificates for
HTTPS targets. Dashboard assets and the SQLite schema are embedded in the
binary.

## Verify collection

1. On the Docker host, open <http://127.0.0.1:9090>. For a remote VPS, use the
   [SSH tunnel](security.md#remote-access) and open <http://127.0.0.1:19090>
   on your machine.
2. Select the application target you configured and allow one or two polling
   intervals for metrics to appear.
3. Check that **Last poll** shows **Successful**. Application health comes
   from a separate check when the integration exposes it.
4. If request and latency charts are empty, send normal traffic to the
   application and wait for another poll.

## Troubleshoot failed collection

If the target shows **DOWN** or **Last poll** shows a failure:

- Whether you use one Compose file or separate projects, use the
  [`docker inspect` command above](#run-statlite-as-a-separate-compose-project)
  on both the application and StatLite containers. Confirm that they share
  a Docker network.
- Check the target's service name or host address, port, and metrics endpoint.
  Use the internal port for a container target.
- Confirm the application exposes the metrics required by its integration and
  that the metrics listener accepts connections beyond loopback inside the
  application container.
- From the directory containing the Compose file that defines StatLite, run
  `docker compose logs statlite` and check for collection errors.

If the latest poll succeeded but the application status shows **Unhealthy**,
check the application's health endpoint.

## Build locally

From the repository root:

```bash
docker build \
  --build-arg VERSION=dev \
  -t statlite:local \
  .
```

Check the embedded version:

```bash
docker run --rm statlite:local --version
```

For local development, the bundled image configuration listens on
`0.0.0.0:9090` inside the container and the example above restricts access at
the host port.

Application examples are available under `examples/`, including the Spring
Boot and Python FastAPI demos.

## Maintainer pre-release image

Maintainers may publish a temporary `:dev` image for pre-release verification.
Build and inspect it from the repository root:

```bash
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --build-arg VERSION=dev \
  --tag ghcr.io/pvrlabs/statlite:dev \
  --push \
  .

docker buildx imagetools inspect ghcr.io/pvrlabs/statlite:dev
```

See the [published container images](https://github.com/PVRLabs/statlite/pkgs/container/statlite)
and [release notes](https://github.com/PVRLabs/statlite/releases) for versioned
and `:latest` images.
