#!/bin/sh
set -eu

metrics_url='http://statlite:9090/api/v1/metrics?target=spring-demo'
# A retained volume can already contain HTTP observations from a previous run.
started_at=$(date -u +%Y-%m-%dT%H:%M:%S)
echo 'Waiting for StatLite to record Spring HTTP metrics...'
for attempt in $(seq 1 60); do
    if curl --noproxy '*' -fs --max-time 3 "$metrics_url" |
        sed -n 's/.*"latest_http_observation_at"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' |
        awk -v started_at="$started_at" 'substr($0, 1, 19) >= started_at { fresh = 1 } END { exit !fresh }'; then
        exec sh /demo/generate-traffic.sh
    fi
    sleep 2
done

echo 'Timed out waiting for Spring HTTP metrics. Check the app and statlite logs.' >&2
exit 1
