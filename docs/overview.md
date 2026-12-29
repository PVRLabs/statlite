# 24-Hour Overview

Available since: v0.11.4-dev

Choose **24-Hour Overview** from **View**, or bookmark `/overview`.
Each target has 23 completed hours followed by the current hour **In progress**.
Read from oldest to newest. Hover over or focus a cell for a preview.
Click, tap or press Enter on a focused cell to keep its details open.

![Eight targets in the 24-Hour Overview with rolling 5xx rates and latency, a monitoring gap, and the payments-springboot incident expanded at 03:00 UTC](images/overview.webp)

## Investigate an overnight incident

Suppose `payments-springboot` shows a yellow **!** at 02:00 and a red **×** at 03:00.
Select the first cell. If it reports 12 HTTP 5xx responses in 840 requests,
about 1.4% of the observed requests failed with server errors. Select the
next cell. A dependency reported unhealthy during that hour. The sequence
alone cannot establish what caused the errors or how long the problem lasted.

Choose the target name to open its [dashboard](dashboard.md). It keeps your
previous dashboard range. Choose **24h** to see the overnight charts and
compare the timing with application logs. You can also switch targets from
**View** or use the browser's Back and Forward buttons.

When browser storage is available, StatLite remembers your last view and
dashboard range separately. Visiting `/` restores that view. New visitors
and visitors whose saved target is gone start on the first configured
target. Explicit links such as `/?target=payments-springboot&range=24h` take precedence.
Navigation still works with storage blocked.

## Read the hourly evidence

The most severe condition wins. Select a cell to see all recorded reasons,
including missing observations.

| Symbol | Meaning |
| --- | --- |
| Red × | The application or a dependency explicitly reported unhealthy, possibly during a failed collection. |
| Yellow ! | Collection failed, a 5xx counter increased, a restart was recorded, or latency or host usage crossed a warning threshold. |
| Gray – | Too few usable observations to judge the hour. |
| Green • | Enough observations and no detected issues. A metrics-only target can qualify. |

For example, if monitoring stopped from 01:10 until 01:25, the hour can
appear gray even if the application served traffic throughout. A recorded
collection failure instead gives a warning and can appear alongside missing
observations. Neither proves downtime. Green cannot prove continuous uptime.

Latency warns when the request-weighted mean exceeds one second across at
least 20 matched requests. Host pressure requires two consecutive readings
of at least 90% for the same resource (CPU, memory or disk) at normal cadence.
Ordinary 4xx responses alone do not trigger warnings.

Hours start on UTC hour boundaries and appear in your browser's time zone.
Poll start time determines the cell. A poll exactly on the boundary starts
the new hour. The current cell includes only observations through the
generation time. Even one usable reading can qualify for green so far.
While visible, the overview refreshes every five minutes. If a refresh
fails, check the generation time before relying on the retained snapshot.

## Compare the last hour with a cell

At 08:30 UTC, **Last hour** covers 07:30 up to but excluding 08:30 UTC.
The newest cell covers 08:00 to 09:00 UTC with the last half still to come.

**5xx** shows the percentage of matched requests with server errors.
**Avg latency** divides total request duration by matched requests.
It cannot tell you the 95th percentile. Each measure uses its own valid
counter pairs, so one may be available without the other.

- **Unavailable** means there were no matched requests or insufficient
  measurements, including after a counter reset. It does not mean zero.
- **Partial** means the value covers incomplete evidence.
- An asterisk marks an extended interval between readings. StatLite assigns
  the entire change to the later poll, so a value can include traffic from
  before the displayed interval.

## Using the overview with agents and automation

Use an AI agent authorized to see target and incident data. If it can run
commands on the StatLite host and you use the default listener, try this prompt.

> Run `curl -fsS http://127.0.0.1:9090/api/overview` on the StatLite host.
> Summarize what needs attention first. Review the 23 completed hours and
> label the current hour as in progress. For each affected target and UTC
> hour, explain every true flag in `Reasons`, including HTTP 5xx errors,
> elevated latency and restarts. Distinguish reported application or
> dependency health failures from collection failures and missing data.
> Flag partial measurements. Avoid inferring downtime or root cause.

If the agent cannot run commands on the host, run this command there and
give the agent the returned JSON to summarize.

```sh
curl -fsS http://127.0.0.1:9090/api/overview
```

This internal endpoint is outside [API v1](api.md). Its response and
classification rules may change without notice. Apply the same
[access controls](security.md) to `/api/overview` as to the dashboard.
