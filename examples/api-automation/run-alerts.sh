#!/bin/sh
# Schedule this launcher for one target. Run both checks even if one is UNKNOWN.
set -eu
umask 077
scripts=$(dirname "$0")
set -a
. "$HOME/.config/statlite-alerts/health.env"
set +a
state="$HOME/.local/state/statlite-alerts"
# An overlapping scheduled invocation must not report a fresh heartbeat.
exec 8>"$state/run.lock"
flock -n 8 || exit 2
case ${CHECK_HEALTH-true}:${CHECK_HTTP_5XX-true} in
  true:true|true:false|false:true) ;;
  *) echo 'Use true or false for each check and enable at least one' >&2; exit 2 ;;
esac
result=0
if [ "${CHECK_HEALTH-true}" = true ]; then
  CHECK_NAME="$LABEL health" STATE_FILE="$state/$NOTIFIER-health.state" \
    "$scripts/$NOTIFIER" "$scripts/check-status.sh" || result=2
fi
if [ "${CHECK_HTTP_5XX-true}" = true ]; then
  STATLITE_SCHEDULED_HTTP=1 CHECK_NAME="$LABEL HTTP 5xx rate" STATE_FILE="$state/$NOTIFIER-http.state" \
    "$scripts/$NOTIFIER" "$scripts/check-http-5xx.sh" || result=2
fi
[ "$result" = 0 ] || exit "$result"

# Optional dead man's switch. Keep the secret ping URL out of argv and logs.
case ${HEARTBEAT_URL:-} in
  '') exit 0 ;;
  *[!A-Za-z0-9_./:-]*) echo 'Invalid heartbeat URL' >&2; exit 2 ;;
  https://?*/?*) ;;
  *) echo 'Expected an HTTPS heartbeat URL' >&2; exit 2 ;;
esac
status=$(printf 'url = "%s"\n' "$HEARTBEAT_URL" |
  curl -q --config - --silent --max-time 10 --output /dev/null \
    --write-out '%{http_code}' 2>/dev/null) || status=failed
case $status in 2??) ;; *) echo 'Heartbeat failed' >&2; exit 2 ;; esac
