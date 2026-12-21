# Build a custom notifier

[ntfy](notify-ntfy.sh) and [Telegram](notify-telegram.sh) are reference
implementations. To send alerts somewhere else, write a small shell script
that delivers a prepared message. Keep your existing API checks, thresholds,
cron job or systemd timer, and optional heartbeat.

If you only want to change how much information appears in a message, try
[`ALERT_DETAIL`](alerts.md#notification-detail) first.

## Try it locally

On Linux, save this as `notify-custom.sh` beside [notify-common.sh](notify-common.sh).
It prints messages to your terminal so you can test transitions without
sending anything externally.

```sh
#!/bin/sh
set -eu
umask 077

fail() { printf 'Custom notifier: %s\n' "$1" >&2; exit 2; }

deliver() {
  printf '%s\n' "$message" || fail 'delivery failed'
}

. "$(dirname "$0")/notify-common.sh"
```

From that directory, run the following with the
[shared prerequisites](alerts.md#prepare-the-account) installed. The test
uses a temporary state file and simulated check results.

```sh
chmod +x notify-custom.sh
(
  set -eu
  testdir=$(mktemp -d)
  trap 'rm -f "$testdir/state" "$testdir/state.lock"; rmdir "$testdir"' EXIT
  export STATE_FILE="$testdir/state" CHECK_NAME='Shop health' ALERT_DETAIL=summary
  ./notify-custom.sh true
  ./notify-custom.sh false
  ./notify-custom.sh false
  ./notify-custom.sh true
)
```

The first healthy result is silent. The second failure repeats the same
condition, so you should see exactly two messages.

```text
ALERT: Shop health
RECOVERY: Shop health
```

## Replace the delivery step

Replace the `printf` inside `deliver` with your delivery command. The shared
script runs the check passed as `"$@"`, locks `STATE_FILE`, compares the
result with the previous state and calls `deliver` only for a new alert or
recovery. It builds `$message` from `CHECK_NAME` and the selected detail.
Custom notifiers default to `summary`.

- Pass `"$message"` as plain text. For JSON, use an encoder as in
  [notify-telegram.sh](notify-telegram.sh). Avoid forwarding raw check output.
- Return successfully only when the destination accepts the message. Set a
  timeout and check both transport and service errors. Call
  `fail 'delivery failed'` on failure so the job exits 2 and the previous
  state survives for a retry. Let the function return on success so the
  shared script can save state.
- If the command needs a payload file, you can write to `"$temporary"`.
  Leave it in place. The shared script rewrites it with the pending state
  before renaming it atomically.
- Store credentials in the [protected configuration](alerts.md#prepare-the-account).
  Keep secrets out of command arguments, diagnostics, labels and check output.
  The shared formatter cannot identify arbitrary custom credentials.

## Send to an HTTP webhook

For a webhook that accepts a plain-text POST and returns HTTP 2xx on
success, replace the entire `deliver` function in the terminal example.
Keep the final line that loads `notify-common.sh`.

First create a private curl configuration as the scheduling user, after
[preparing the account](alerts.md#prepare-the-account).

```sh
umask 077
touch "$HOME/.config/statlite-alerts/webhook.curl"
chmod 600 "$HOME/.config/statlite-alerts/webhook.curl"
```

Edit `webhook.curl` privately. Use the final HTTPS endpoint and omit the
header line if the service requires no bearer token. Keep this file outside
the repository and writable only by its owner.

```text
url = "https://notify.example.org/hooks/alerts"
header = "Authorization: Bearer replace-in-editor"
```

Use this function in `notify-custom.sh`:

```sh
deliver() {
  printf '%s' "$message" >"$temporary" || fail 'could not write payload'
  status=$(curl -q --config "$HOME/.config/statlite-alerts/webhook.curl" \
    --proto '=https' --connect-timeout 5 --max-time 10 --silent \
    --header 'Content-Type: text/plain; charset=utf-8' --data-binary "@$temporary" \
    --output /dev/null --write-out '%{http_code}' 2>/dev/null) ||
    fail 'webhook delivery failed'
  case $status in
    2??) ;;
    *) fail "webhook rejected delivery (HTTP $status)" ;;
  esac
}
```

The URL, token and message stay out of process arguments. Curl has five
seconds to connect and ten seconds overall. Redirects fail without forwarding
credentials. If the service expects JSON or reports errors in a successful
HTTP response, adapt the payload and validate the response before returning.

## Use it with the scheduler

Set the executable filename in `health.env` alongside any delivery settings.

```sh
NOTIFIER='notify-custom.sh'
```

Run the [delivery test](alerts.md#test-delivery) and confirm that both
messages reach the destination. Test a rejected delivery with temporary
state too. After correcting the failure, repeat the same check and verify
that delivery is retried.

The [shared launcher](run-alerts.sh) selects the notifier by filename and
keeps separate state for each check. A new filename starts a fresh baseline.
Remove unused provider credentials and review the detail setting when
switching destinations. See [delivery and state](alerts.md#delivery-and-state)
for UNKNOWN results, retries and duplicate delivery.
