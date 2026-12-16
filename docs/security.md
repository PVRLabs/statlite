# Security and Remote Access

StatLite uses deployment-level access controls: its native demo and generated
configurations bind to `127.0.0.1:9090`, keeping the listener off external
network interfaces. Custom configurations must explicitly set `server.listen`;
check that value before starting a deployment. Docker has a separate port
publishing boundary, described below.

## Local deployments and trust boundary

On a trusted machine, loopback access can be appropriate without an additional
authentication layer. StatLite does not implement dashboard or API login;
any client that can reach its listener can read the exposed operational data.
Treat target names, application health, metrics, and history as potentially
sensitive.

Loopback binding reduces network exposure. It does not isolate StatLite from
other local users or processes, compromised software, or requests relayed by
another service on the host. On a shared or untrusted host, use additional
access controls or an isolated deployment appropriate to that environment.
Restrict filesystem access to configuration, target credentials, and the SQLite
database as well.

## Remote access

Choose an access boundary that admits only intended users:

- **SSH tunnel:** keep StatLite on loopback and forward a local port through SSH.
- **VPN:** restrict access to authorized VPN peers using VPN access rules and
  host firewall rules. If clients connect directly, bind StatLite to the VPN
  address and ensure it is unreachable through public interfaces.
- **Authenticating HTTPS reverse proxy:** keep StatLite private behind the
  proxy and require authentication for every request.

When deployed on a VPS, StatLite runs entirely there. The dashboard and its
SQLite database stay on the VPS. Binding to `127.0.0.1` keeps the dashboard
unreachable directly through the VPS's external network interfaces. SSH
authenticates and encrypts the connection to the VPS, so you can view the
dashboard in your local browser using your existing SSH client, with no
additional app or StatLite login required.

For an SSH tunnel, replace `user@server` with your SSH destination:

```sh
ssh -N -o ExitOnForwardFailure=yes \
  -L 127.0.0.1:19090:127.0.0.1:9090 user@server
```

Keep the tunnel running and open <http://127.0.0.1:19090> on your machine.
The remote StatLite listener stays at `127.0.0.1:9090`.

## HTTPS and Basic Auth with Caddy

This example runs Caddy 2.8 or newer and StatLite on the same host. Keep
StatLite configured with:

```yaml
server:
  listen: "127.0.0.1:9090"
```

Use a domain you control, point its DNS records at the proxy host, and allow
inbound ports 80 and 443 to Caddy. Caddy needs outbound access to obtain
certificates and writable, persistent certificate storage. Keep port 9090
private. See Caddy's [automatic HTTPS requirements](https://caddyserver.com/docs/automatic-https).

Generate a password hash interactively so the password is not included in
shell history:

```sh
caddy hash-password
```

In `/etc/caddy/Caddyfile`, replace `statlite.example.com` with your domain and
`REPLACE_WITH_GENERATED_HASH` with the complete output hash. Choose your own
strong password; `operator` is the login username:

```caddyfile
statlite.example.com {
    basic_auth {
        operator REPLACE_WITH_GENERATED_HASH
    }
    reverse_proxy 127.0.0.1:9090
}
```

Validate and reload an installed Caddy systemd service:

```sh
sudo caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
sudo systemctl reload caddy
```

Open your `https://` URL and sign in. Caddy obtains and renews a certificate
and redirects HTTP to HTTPS. Always use HTTPS when sending Basic Auth
credentials. See the [Caddy Basic Auth reference](https://caddyserver.com/docs/caddyfile/directives/basic_auth).

## HTTPS and Basic Auth with Nginx

Run Nginx on the VPS host. Keep the native StatLite listener on
`127.0.0.1:9090` or use the same loopback address for the
[Docker port publication](#docker-deployments). Point your domain at the
proxy, provision a trusted TLS certificate and key for it, and allow
inbound TCP 443 to Nginx. Keep port 9090 private.

Create a dedicated password file with `htpasswd` (provided by
`apache2-utils` on Debian and Ubuntu). The command prompts for a password.
Make the file readable by the Nginx worker group (`www-data` on Debian and
Ubuntu). Omit `-c` when adding users to an existing file.

```sh
sudo htpasswd -cB /etc/nginx/statlite.htpasswd operator
sudo chown root:www-data /etc/nginx/statlite.htpasswd
sudo chmod 0640 /etc/nginx/statlite.htpasswd
```

Add this server block to your Nginx configuration. Replace the example
domain and certificate paths with your own. Include the full certificate chain.

```nginx
server {
    listen 443 ssl;
    server_name statlite.example.com;

    ssl_certificate     /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;

    auth_basic "StatLite";
    auth_basic_user_file /etc/nginx/statlite.htpasswd;

    location / {
        proxy_pass http://127.0.0.1:9090;
        proxy_set_header Host $host;
        proxy_set_header Authorization "";
    }
}
```

Validate and reload an installed Nginx systemd service:

```sh
sudo nginx -t
sudo systemctl reload nginx
```

Browse to your HTTPS URL. Use HTTPS for every authenticated request.
See the Nginx [HTTPS](https://nginx.org/en/docs/http/configuring_https_servers.html)
and [Basic Auth](https://nginx.org/en/docs/http/ngx_http_auth_basic_module.html)
references.

<a name="protect-the-whole-listener"></a>

## Verify proxy access

Both proxy recipes apply authentication to every proxied path, covering the
dashboard, assets, `/api/*` (including `/api/v1/*`), `/statlite/metrics`, and
`/healthz`. Protecting only the dashboard HTML leaves operational data exposed.
API clients must use the same VPN, tunnel, or proxy authentication as browsers.
Local self-monitoring can continue to use the private loopback listener.

Do not expose a second listener or published port that bypasses the proxy.
From an external client, verify that requests without credentials to both `/`
and `/api/v1/status?target=app` return `401`, that valid credentials allow
access, and that direct connections to port 9090 are unavailable. Substitute
your configured target name. Curl prompts for the password when given a
username alone:

```sh
curl -sS -o /dev/null -w '%{http_code}\n' https://statlite.example.com/
curl -sS -o /dev/null -w '%{http_code}\n' 'https://statlite.example.com/api/v1/status?target=app'
curl -fsS --user operator 'https://statlite.example.com/api/v1/status?target=app'
```

## Docker deployments

The bundled image listens on `0.0.0.0:9090` **inside the container** so Docker
can forward traffic to it. Restrict the host publication explicitly:

```sh
docker run --rm \
  -p 127.0.0.1:9090:9090 \
  ghcr.io/pvrlabs/statlite:latest
```

Publishing with `-p 9090:9090` binds all host interfaces by default and may
expose StatLite directly to public networks. Do not rely on the container's
internal address or a host firewall assumption as the access boundary.
On Linux, Docker-published ports can bypass UFW-style host firewall rules
because traffic is diverted before UFW's filtering, as explained in
[Docker's firewall documentation](https://docs.docker.com/engine/network/packet-filtering-firewalls/#docker-and-ufw).
Use Docker Engine 28 or newer: older releases can expose loopback-published
ports to hosts on the same network segment. Check Docker's
[port publishing behavior](https://docs.docker.com/engine/network/port-publishing/)
and verify reachability from another machine.

Host-side Caddy and Nginx can proxy to the loopback-published port using
the configurations above. If Caddy or Nginx runs in a container,
`127.0.0.1` refers to the proxy container itself. Connect the proxy and
StatLite to the same trusted Docker network. Configure the proxy to connect
to StatLite by its service name on internal port 9090. In this setup, omit
StatLite's host port publication and publish only the proxy ports required
for remote access.

See [Docker](docker.md) for configuration mounts and persistent storage.

## Monitored application endpoints

The access boundary above protects StatLite. Monitored applications' health
and metrics endpoints need their own network restrictions or authentication.
Target-side [Basic Auth configuration](configuration.md#basic-auth), where
supported by the integration, supplies credentials for polling an application;
it does not authenticate users accessing StatLite.
