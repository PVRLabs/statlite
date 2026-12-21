# Send alerts with ntfy

Start here for phone notifications. The free hosted option works without
running your own server.

1. Install the [ntfy app](https://ntfy.sh/) and subscribe on `ntfy.sh`
   to a new random topic. For example, generate a name with
   `openssl rand -hex 16`. Other recipients can subscribe to the same topic
   on the same server without changing StatLite.
2. [Prepare the scheduling account](alerts.md#prepare-the-account). In the
   protected `health.env`, save the following settings. Replace the placeholder
   with the exact topic you subscribed to.

   ```sh
   NOTIFIER='notify-ntfy.sh'
   NTFY_URL='https://ntfy.sh/replace-with-your-random-topic'
   # NTFY_TOKEN='replace-with-publisher-access-token'
   ```

3. Run the [delivery test](alerts.md#test-delivery). Look for
   `ALERT: StatLite test` and `RECOVERY: StatLite test` in the app.
   Then [schedule the checks](alerts.md#configure-the-checks).

Anyone who knows a public topic can read messages and publish their own.
Random names reduce accidental discovery and provide no authentication.
Choose a short public-safe label. With the default `ALERT_DETAIL=summary`,
the bundled health and HTTP checks add
one line of detail, limited to 240 characters. Health alerts identify failed
collection or the unhealthy application or dependency. Only `DOWN` and
`OUT_OF_SERVICE` are shown verbatim. Other configured unhealthy values
appear as `reports unhealthy`. HTTP alerts include the observed rate,
threshold and request count. For example:

```text
ALERT: Shop health
Dependency health is DOWN.

ALERT: Shop HTTP 5xx rate
5xx rate 8% exceeds 5% across 100 requests
```

Custom checks in summary mode send only the prefix and `CHECK_NAME`.
This path works without jq if your check does. The bundled API checks and
[full detail mode](alerts.md#notification-detail) use jq. Review the privacy
warning before enabling full detail on a protected topic.

For access control, use a protected topic on a server or plan that supports
it. Set `NTFY_TOKEN` to an [ntfy access token](https://docs.ntfy.sh/publish/#access-tokens)
with publish permission. Subscribers need read permission and their own
app authentication. A publisher token alone does not make a public topic
private. For self-hosting, change the subscription server and use your full
topic URL, such as `https://notify.example.org/team-alerts`. Use a direct
endpoint without redirects, query strings or embedded credentials. Tokens
require HTTPS. Plain HTTP is for trusted local testing only.

The script requires an HTTP 2xx response. Check the topic, permissions,
server limits and connectivity if delivery fails. Server acceptance cannot
confirm that a device has displayed the message.

## Verification

On 2026-12-21, a synthetic failing check followed by a successful check sent
`ALERT: StatLite test` and `RECOVERY: StatLite test` to a disposable free
ntfy.sh topic. Both messages were read back through the JSON subscription
API. Phone display was not tested. The [local tests](README.md#test-without-sending-external-messages)
used a loopback HTTPS server for bearer headers, message contents, redirects,
HTTP errors, connection failure and retries. No live token was used.
