# Schedule health and HTTP 5xx alerts

These Linux examples run two independent API checks for one target. An
external shell script tracks transitions and sends notifications. StatLite
does no scheduling or delivery.

## Prepare the account

Use an unprivileged account such as `statlite-alerts` with home directory
`/home/statlite-alerts`. Install this directory together under
`/opt/statlite/examples/api-automation` with executable scripts. The examples
use `/bin/sh`, curl, jq, util-linux flock, mktemp and either cron or systemd.
Run setup and tests as the scheduling user.

```sh
umask 077
mkdir -p "$HOME/.config/statlite-alerts" "$HOME/.local/state/statlite-alerts"
chmod 700 "$HOME/.config/statlite-alerts" "$HOME/.local/state/statlite-alerts"
touch "$HOME/.config/statlite-alerts/health.env"
chmod 600 "$HOME/.config/statlite-alerts/health.env"
```

Choose [ntfy](ntfy.md) (recommended) or [Telegram](telegram.md) and follow
its setup steps. Edit `$HOME/.config/statlite-alerts/health.env` privately.
The launcher sources this file as trusted shell code and exports its values.
Keep secrets out of history, repositories, tracing and logs. Privileged local
processes can read environment variables. Use only trusted checks.

## Test delivery

Run this with the provider settings saved. It uses temporary state and
simulates an alert and recovery without touching the monitored application.

```sh
(
  set -eu
  set -a
  . "$HOME/.config/statlite-alerts/health.env"
  set +a
  cd /opt/statlite/examples/api-automation
  testdir=$(mktemp -d)
  trap 'rm -f "$testdir/state" "$testdir/state.lock"; rmdir "$testdir"' EXIT
  export STATE_FILE="$testdir/state" CHECK_NAME='StatLite test'
  "./$NOTIFIER" sh -c 'exit 1'
  "./$NOTIFIER" true
)
```

Confirm both messages at the destination. A healthy first run alone sends
nothing and cannot verify credentials.

## Configure the checks

Append settings like these to `health.env`. Match the configured target name
exactly. Use a short display label without hostnames, internal URLs, IP
addresses or credentials.

```sh
BASE_URL='http://127.0.0.1:9090'
TARGET='my-app'
LABEL='Shop'
# ALERT_DETAIL=summary
CHECK_HEALTH=true
CHECK_HTTP_5XX=true
UNHEALTHY_VALUES='DOWN,OUT_OF_SERVICE'
MAX_POLL_AGE_SECONDS=180
MAX_HEALTH_AGE_SECONDS=300
MIN_REQUESTS=20
MAX_5XX_RATE=0.05
MAX_HTTP_AGE_SECONDS=180
```

Run `/opt/statlite/examples/api-automation/run-alerts.sh` manually.

- **Shop health** uses `/api/v1/status`. A recent failed collection can
  indicate unavailability, including an unreachable metrics endpoint.
  It does not prove a user-facing outage. Exact configured unhealthy app
  or dependency values also trigger an alert. Recovery requires fresh
  successful collection and reported application health.
- **Shop HTTP 5xx rate** uses `/api/v1/metrics`. The latest usable HTTP
  minute point must have at least 20 requests and a 5xx rate strictly above
  5% to alert. Missing paired status data, low traffic or stale observations
  give UNKNOWN. See [check semantics](README.md#how-the-checks-handle-missing-data).

Both checks default to enabled. Set `CHECK_HTTP_5XX=false` for health-only
monitoring when request counts or 5xx rates are unsupported. Set
`CHECK_HEALTH=false` for HTTP-only monitoring if application health is
unreported. Use lowercase `true` or `false` and enable at least one check.
Disabled checks keep their previous state. When both are enabled, a failure
in one still allows the other to run.

On a test target, stop the metrics endpoint or
generate enough 5xx responses, wait for collection, rerun the launcher and
verify the alert. Restore healthy conditions and verify recovery after fresh
data arrives.

## Notification detail

With `ALERT_DETAIL` unset, ntfy uses `summary` and Telegram uses `full`.
Set `ALERT_DETAIL=summary` or `ALERT_DETAIL=full` in `health.env` to override
either default. Review explicit overrides when switching providers.
Changes apply to the next alert or recovery and leave saved state intact.
Both modes show HTTP rates as percentages. Standalone checks print fractions.

- `summary` includes up to 240 characters of selected details from
  the bundled health and HTTP checks. Other commands send only the label
  and alert or recovery prefix.
- `full` includes up to 1,000 characters from the first line of the check’s
  normal output. For example, a dependency failure can include the
  application’s status too.

```text
ALERT: Shop health
Application health is UP; Dependency health is OUT_OF_SERVICE.
```

**Privacy warning** Keep `summary` for public topics. Use `full` only with
trusted recipients and checks whose output you have reviewed. It can expose
source-specific health values and custom check output. Both modes omit
stderr, transport diagnostics and UNKNOWN results. The formatter drops
detail lines containing configured provider tokens, endpoint URLs or common
credential patterns. It cannot recognize every secret. Keep credentials out
of labels and check output.

## Schedule the launcher

Choose one scheduler. In the scheduling user's `crontab -e` use

```cron
PATH=/usr/local/bin:/usr/bin:/bin
* * * * * /opt/statlite/examples/api-automation/run-alerts.sh
```

Configure a destination for cron errors. Alternatively, as administrator
install `/etc/systemd/system/statlite-alerts.service`

```ini
[Unit]
Description=Check StatLite health and HTTP errors
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
User=statlite-alerts
Environment=PATH=/usr/local/bin:/usr/bin:/bin
ExecStart=/opt/statlite/examples/api-automation/run-alerts.sh
UMask=0077
```

and `/etc/systemd/system/statlite-alerts.timer`

```ini
[Unit]
Description=Run StatLite checks every minute

[Timer]
OnBootSec=1min
OnUnitInactiveSec=1min

[Install]
WantedBy=timers.target
```

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now statlite-alerts.timer
sudo systemctl list-timers statlite-alerts.timer
sudo journalctl -u statlite-alerts.service
```

The timer waits at least a minute after completion and may coalesce wakeups.
Allow for StatLite's poll interval when choosing freshness limits. Short
outages and spikes between polls or runs can be missed.

## Delivery and state

Checks return 0 for OK, 1 for alert and 2 for UNKNOWN. The notifiers send
the first alert, suppress repeats and send recovery on return to OK.
They exit 0 for handled results (including unchanged state and a busy check
lock). For scheduled HTTP checks, a fresh request count below `MIN_REQUESTS`
returns UNKNOWN (exit 2) with the marker `LOW_TRAFFIC`. The shared notifier
treats this as a successful run without changing state or sending recovery.
Other UNKNOWN results, unexpected check exits and delivery failures return 2 and
leave state unchanged. Review scheduler errors. A failed send retries on the
next run if the transition still applies. A lost response can cause duplicate
notifications. There is no queue for outages that end before delivery.

Keep state private and persistent. Never remove live lock files. Each target,
condition and destination needs separate state. The launcher uses one account
for one target and separates providers and conditions by filename. Change
`NOTIFIER` and credentials in the config to switch providers without editing
jobs. When changing targets or destinations within a provider, use fresh
state paths to avoid suppressing alerts.

To send messages elsewhere, [build a custom notifier](custom-notifiers.md).
The example reuses the same checks, state handling and scheduler.

## Optional heartbeat

To detect a stopped scheduler, unreachable StatLite API or offline monitoring
host, create an independent dead man's switch such as a [Healthchecks.io](https://healthchecks.io/)
check. Set its period to the expected cadence and allow several minutes of
grace for timer delays and network timeouts. Configure its own missing-ping
notification and save its secret HTTPS ping URL in `health.env`:

```sh
HEARTBEAT_URL='https://hc-ping.com/replace-with-your-check-uuid'
```

The launcher pings after all enabled notifiers succeed, including handled
alerts and fresh low-traffic minutes. An unreachable API, missing or stale
observations, a missing rate at sufficient volume, delivery failure or an
overlapping launcher skips the ping. Ping failures also fail the job. Verify a successful
ping in the service and test a missed run before relying on it. Leave the
variable unset to disable external pings.
