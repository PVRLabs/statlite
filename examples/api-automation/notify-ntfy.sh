#!/bin/sh
# Only the bundled health and HTTP checks supply public-safe details.
set -eu
umask 077
fail() { echo "ntfy notifier: $1" >&2; exit 2; }
# Restrict curl config to one simple topic URL and optional bearer token.
case ${NTFY_URL:-} in
  *[!A-Za-z0-9_./:-]*) fail 'invalid NTFY_URL' ;;
  https://?*/?*|http://?*/?*) ;;
  *) fail 'NTFY_URL must include the server and topic' ;;
esac
case ${NTFY_TOKEN:-} in *[!A-Za-z0-9_-]*) fail 'invalid NTFY_TOKEN' ;; esac
case $NTFY_URL in http://*) [ -z "${NTFY_TOKEN:-}" ] || fail 'tokens require HTTPS' ;; esac

deliver() {
  printf '%s' "$message" >"$temporary" || fail 'could not write notification'
  # Keep the topic and credentials out of argv and diagnostics.
  status=$({
    printf 'url = "%s"\n' "$NTFY_URL"
    if [ -n "${NTFY_TOKEN:-}" ]; then
      printf 'header = "Authorization: Bearer %s"\n' "$NTFY_TOKEN"
    fi
  } | curl -q --config - --silent --connect-timeout 10 --max-time 20 \
    --header 'Content-Type: text/plain' --data-binary "@$temporary" \
    --output /dev/null --write-out '%{http_code}' 2>/dev/null) ||
    fail 'delivery failed; state unchanged'
  case $status in 2??) ;; *) fail 'delivery rejected; state unchanged' ;; esac
}
. "$(dirname "$0")/notify-common.sh"
