# Reading the StatLite dashboard

Charts show the selected target and time range. What a target reports depends
on its [integration](integrations.md) and configuration.

Select **1h** to see individual polls. In this example, StatLite polls the
payments API once a minute. The brief rise in average latency just before
3 PM is easier to see here than in the five-minute averages on **24h**.

![One hour of payments-springboot traffic with scattered client errors, a brief latency spike and a sawtooth pattern in JVM heap usage](images/dashboard-1h.webp)

To compare incidents across targets, choose **24-Hour Overview** from
**View**. The [overview guide](overview.md) explains the hourly symbols
and how to return to a target.

For recognized integrations, the name beside the selected target opens its
guide in a new tab. A valid custom Metrics v1 producer identifier appears as
plain text. When the identifier is missing or invalid, the generic StatLite
Metrics v1 label links to the integration index.

## Polls, time ranges, and missing data

StatLite collects measurements at the target's configured polling interval.
The actual time between usable readings can vary. A request or error count is
the increase in the corresponding cumulative counter between usable readings
from the same application run. At poll resolution, the count is plotted at the
later poll. A prior reading can come from before the selected range, so the
first displayed count can include earlier activity.

| Range | Chart resolution | Chart refresh interval |
| --- | --- | --- |
| 1h | Individual polls | 30 seconds |
| 24h | 5-minute buckets using all available polls | 30 seconds |
| 7d | 30-minute buckets, normally using the first and last polls in each bucket for each application run | 1 minute |
| 30d | 2-hour buckets, normally using the first and last polls in each bucket for each application run | 2 minutes |
| 90d | 6-hour buckets, normally using the first and last polls in each bucket for each application run | 5 minutes |

The dashboard loads charts when you open it or change the target or range.
While the tab is visible, current status, latest runtime readings, current disk
usage, Attention, and recent events refresh every 30 seconds. The dashboard
also checks more frequently for the first usable readings during startup.
Periodic refresh pauses in hidden tabs and resumes with a fresh load when you
return. Chart refresh continues as the time window moves, even between polls.
If a refresh fails, the dashboard marks the affected section and keeps any
data already loaded for that target and range.

The dashboard requests the native latest point and current disk usage via
`/api/summary?current=true`. This opt-in adds `latest_point` and
`current_host_disk` when readings are available in the selected range.

Buckets align to UTC clock boundaries. The first partial bucket is labeled
with the effective range start. If no bucket contains multiple chart points,
the dashboard keeps the individual point timestamps. The
[`--raw-series` troubleshooting option](configuration.md) uses individual
polls throughout. All five ranges are always available. Shorter retention can
limit the visible history while the selected range keeps its chart resolution.

The Requests and HTTP errors tooltips show the current configured polling
interval for individual polls, when available. Historical data may have been
collected at a different cadence. For aggregated ranges, the tooltip shows the
nominal bucket size, including when sparse data is plotted at poll resolution.

Missing readings leave blanks. A zero count means the counter was observed and
did not increase. StatLite skips entirely empty buckets, so adjacent points
can have a longer time between them than their spacing suggests. Check their
timestamps if polls were missed. If a counter remains usable across a polling
gap, the next reading can include all the activity since the earlier reading.
StatLite assigns that increase to the later poll or its bucket without
spreading it across the gap.

An **extended interval** in a chart tooltip means the value may include
activity from before the displayed interval. This can happen after incomplete
polls; delayed polls or changes to the configured polling interval can also
affect the indication.

A detected application restart or a drop in a counter breaks the comparison.
The first reading after the break establishes a new baseline. Traffic between
the last reading before the break and the new baseline may be missing from
the chart. A counter with no usable earlier reading also has no count for that
interval.

Request and error counts and average latency in the 7d, 30d, and 90d views
are approximate. Sampling can skip intermediate readings that would reveal a
counter drop or provide a different baseline. Counts may shift between buckets or differ from
the totals calculated using every poll. Treat the charts as trends. The
displayed counts have no per-second normalization.

## Requests

The number of HTTP requests counted by the integration during each displayed
interval. An aggregated point sums the available counter increases assigned
to its bucket. Which traffic is included depends on the target's instrumentation.
The chart has no values if the integration supplies no request counter or
there are no comparable readings in the range.

## HTTP errors

The number of HTTP responses in each displayed interval for each reported
series. The 4xx series covers client error responses and includes 404. The
404 series breaks out that subset. The 5xx series covers server error
responses. Adding 404 to 4xx would count those responses twice.

Aggregation sums the available increases independently for each series.
Instrumented traffic and status coverage vary by integration. A series is
unavailable if the corresponding counter is absent or has no comparable
readings in the range.

## Average latency (ms)

The mean duration of covered requests, in milliseconds. StatLite divides the
increase in cumulative request time by the request count over the same
interval. An aggregated point weights each available mean by its matching
request count. The mean can hide slow outliers and may cover fewer requests
than the Requests chart shows.

Latency is unavailable when there are no requests, cumulative timing is
missing, or request and timing counters cannot be compared over the same
interval. The Requests, HTTP errors, and Average latency charts show
**No data** individually when another application chart has values. The
application chart group is hidden when all three lack values.

## Process runtime

Runtime memory is shown in MB on the left axis (1 MB on the chart equals
1,048,576 bytes). It typically measures heap in use. Process CPU is shown on
the right axis as a percentage or in CPU cores, depending on the integration.
For core-based readings, 1.00 means the equivalent of one fully used core.
The exact memory and CPU measurements depend on what the target reports.

Buckets show the arithmetic mean of the available readings for each line.
The long ranges normally average the sampled readings, so short spikes may
be missed. Each line needs readings from the target to appear. CPU readings
with conflicting units are omitted. Older readings without units are
interpreted using the current integration's unit and can be inaccurate if the
integration changed. The chart is hidden when both series are unavailable
unless it needs to show a CPU unit conflict.

## Host runtime

RAM used and total capacity are shown in GB on the left axis (1 GB on the
chart equals 1,073,741,824 bytes). Host CPU usage is shown as a percentage on
the right axis. In containers, readings may describe the environment visible
to the target instead of the physical host.

Buckets show the arithmetic mean of the available readings for each line.
Sampling in long ranges can miss short peaks. Each line appears only when
the target provides readings in the selected range. With neither CPU nor
memory readings, the chart is hidden.

## Disk (GB)

Used space and total capacity for one filesystem reported by the target,
shown in GB using the same byte conversion as Host runtime. Buckets show the
arithmetic mean of available readings for each line. The summary above the
chart shows used space, capacity, and percent used from the latest chart-relevant
poll in the range at poll resolution. If that poll lacks a valid pair, the
summary shows **No data** even if older readings are plotted.

The chart requires at least one displayed point with both readings, a positive
capacity, and used space between zero and capacity. It is hidden when the
integration provides no such data in the selected range.
