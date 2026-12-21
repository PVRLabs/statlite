#!/bin/sh
# Wrap a check returning 0 (healthy), 1 (unhealthy), or 2 (unknown).
set -eu
umask 077
fail() { echo "Telegram notifier: $1" >&2; exit 2; }
[ -n "${TELEGRAM_BOT_TOKEN:-}" ] || fail 'TELEGRAM_BOT_TOKEN is required'
[ -n "${TELEGRAM_CHAT_ID:-}" ] || fail 'TELEGRAM_CHAT_ID is required'
# Only these characters are valid in a bot token; also prevent curl config injection.
case $TELEGRAM_BOT_TOKEN in *[!A-Za-z0-9_:-]*) fail 'invalid bot token' ;; esac
command -v jq >/dev/null 2>&1 || fail 'missing dependency: jq'
deliver() {
  # JSON is supplied in a private file; the token URL uses curl config,
  # never argv. Suppress curl diagnostics because they can include the URL.
  payload=$(printf '%s' "$message" |
    jq -Rs '{chat_id: env.TELEGRAM_CHAT_ID, text: .[0:4000]}') || fail 'could not construct Telegram payload'
  response=$(mktemp "${STATE_FILE}.response.XXXXXX") || fail 'could not create response temporary file'
  trap 'rm -f "$temporary" "$response"' EXIT
  printf '%s' "$payload" >"$temporary" || fail 'could not write Telegram payload'
  if ! printf 'url = "https://api.telegram.org/bot%s/sendMessage"\n' "$TELEGRAM_BOT_TOKEN" |
    curl -q --config - --silent --fail --connect-timeout 10 --max-time 20 \
      --header 'Content-Type: application/json' --data-binary "@$temporary" \
      --output "$response" 2>/dev/null; then
    fail 'delivery failed; state unchanged'
  fi
  jq -e '.ok == true' "$response" >/dev/null 2>&1 || fail 'delivery rejected; state unchanged'
}
# Preserve first-line details for existing Telegram installations.
ALERT_DETAIL=${ALERT_DETAIL-full}
. "$(dirname "$0")/notify-common.sh"
