# Sourced by each notifier after defining fail and deliver.
[ "$#" -gt 0 ] || fail 'supply a check command'
[ -n "${STATE_FILE:-}" ] || fail 'STATE_FILE is required'
# Only the two bundled checks generate a restricted summary.
detail_limit=0
export STATLITE_NOTIFICATION_DETAIL=${ALERT_DETAIL-summary}
case $STATLITE_NOTIFICATION_DETAIL in
  summary)
    scripts=$(dirname "$0")
    if [ "$1" -ef "$scripts/check-status.sh" ] || [ "$1" -ef "$scripts/check-http-5xx.sh" ]; then
      detail_limit=240
    fi ;;
  full) detail_limit=1000 ;;
  *) fail 'ALERT_DETAIL must be summary or full' ;;
esac
if [ "$detail_limit" -gt 0 ]; then
  command -v jq >/dev/null 2>&1 || fail 'missing dependency: jq'
fi

# Keep check output off the command line. Drop suspect lines before truncating
# them so a cut-off credential cannot slip through the filter.
format_detail() {
  [ "$detail_limit" -gt 0 ] || return 0
  printf '%s' "$summary" | jq -jRs --argjson limit "$detail_limit" '
    (split("\n")[0] // "" | sub("^(OK|ALERT|RECOVERY): *"; "") |
     gsub("[\u0000-\u001f\u007f]"; " ")) as $line |
    if ($line | test("://|authorization|bearer |(password|passwd|token|secret|api[_-]?key) *[:=]"; "i"))
       or any(env.NTFY_TOKEN, env.TELEGRAM_BOT_TOKEN, env.HEARTBEAT_URL, env.NTFY_URL;
              . as $secret | ($secret // "") != "" and ($line | contains($secret)))
    then "" else $line[0:$limit] end'
}

for dependency in curl flock mktemp; do
  command -v "$dependency" >/dev/null 2>&1 || fail "missing dependency: $dependency"
done
# The caller must provide a private directory. Never remove this lock file:
# replacing it would allow concurrent processes to lock different inodes.
command exec 9>"${STATE_FILE}.lock" || fail 'could not open state lock'
lock_result=0
flock -n -E 75 9 || lock_result=$?
case $lock_result in
  0) ;;
  75) exit 0 ;; # Another invocation owns this state.
  *) fail 'could not lock state' ;;
esac
previous=
if [ -e "$STATE_FILE" ]; then
  previous=$(cat "$STATE_FILE") || fail 'could not read state'
  case $previous in healthy|unhealthy) ;; *) fail 'invalid state file' ;; esac
fi
# Check stdout is a short, user-facing summary. Keep diagnostics and secrets
# on stderr, which is never forwarded. Use trusted checks with this contract.
result=0
summary=$("$@" 2>/dev/null) || result=$?
# A fresh low-volume point cannot establish either an alert or recovery.
# The scheduled job still ran successfully. Leave the previous state intact.
if [ "${STATLITE_SCHEDULED_HTTP:-}" = 1 ] && [ "$result" = 2 ] && [ "$summary" = LOW_TRAFFIC ]; then
  exit 0
fi
case $result in
  0) current=healthy ;;
  1) current=unhealthy ;;
  *) fail 'UNKNOWN: check could not be evaluated; state unchanged' ;;
esac
[ "$current" != "$previous" ] || exit 0
# Prepare the atomic replacement before sending, so unwritable paths fail early.
temporary=$(mktemp "${STATE_FILE}.tmp.XXXXXX") || fail 'could not create state temporary file'
trap 'rm -f "$temporary"' EXIT
trap 'exit 2' HUP INT TERM
printf '%s\n' "$current" >"$temporary" || fail 'could not write state temporary file'
if [ "$current" = unhealthy ] || [ -n "$previous" ]; then
  case $current in unhealthy) prefix=ALERT ;; healthy) prefix=RECOVERY ;; esac
  detail=$(format_detail) || fail 'could not format notification'
  message="$prefix: ${CHECK_NAME:-application health}"
  if [ -n "$detail" ]; then
    message="$message
$detail"
  fi
  # deliver may overwrite $temporary with its payload. Keep the same file
  # in place so we can restore the pending state before the atomic rename.
  deliver
fi
printf '%s\n' "$current" >"$temporary" || fail 'could not write state temporary file'
mv -f "$temporary" "$STATE_FILE" || fail 'could not persist state'
