const assert = require("node:assert/strict");
const { afterEach, beforeEach, test } = require("node:test");

const dashboard = require("./dashboard.js");
const views = require("./navigation.js");
require("./overview.test.js");

beforeEach(resetDashboardState);
afterEach(resetDashboardState);

test("bucket titles clip both edges and native titles use adjacent timestamps", () => {
  const series = { bucket_ms: 300000, end: "2026-12-18T14:12:00Z",
    points: ["14:03", "14:10"].map(time => ({ timestamp: "2026-12-18T" + time + ":00Z" })) };
  const formatter = new Intl.DateTimeFormat([], { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
  const at = time => new Date("2026-12-18T" + time + ":00Z");
  assert.equal(dashboard.intervalTitle(series, 0), formatter.formatRange(at("14:03"), at("14:05")));
  assert.equal(dashboard.intervalTitle(series, 1), formatter.formatRange(at("14:10"), at("14:12")));
  delete series.bucket_ms;
  assert.match(dashboard.intervalTitle(series, 0), /^Observed /);
  const native = new Intl.DateTimeFormat([], { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit" });
  assert.equal(dashboard.intervalTitle(series, 1), native.formatRange(at("14:03"), at("14:10")));
  for (const timestamp of ["invalid", series.points[1].timestamp, at("14:11").toISOString()]) {
    series.points[0].timestamp = timestamp;
    assert.match(dashboard.intervalTitle(series, 1), /^Observed /);
  }
});

test("native intervals show both dates across midnight and New Year", () => {
  for (const month of [6, 11]) {
    const start = new Date(2026, month, 31, 23, 59);
    const end = new Date(+start + 120000);
    const series = { points: [start, end].map(date => ({ timestamp: date.toISOString() })) };
    const title = dashboard.intervalTitle(series, 1);
    for (const date of [start, end]) {
      assert.ok(title.includes(date.toLocaleDateString([], { month: "short" })));
      if (month === 11) assert.ok(title.includes(String(date.getFullYear())));
    }
  }
});

test("extended intervals append a tooltip suffix only for the matching chart and range", () => {
  const series = { bucket_ms: 300000, end: "2026-12-18T14:12:00Z", points: [
    { timestamp: "2026-12-18T14:03:00Z", requests_extended: true },
    { timestamp: "2026-12-18T14:10:00Z", latency_extended: true }
  ] };
  assert.match(dashboard.intervalTitle(series, 0, "requests_extended"), / \(extended interval\)$/);
  assert.doesNotMatch(dashboard.intervalTitle(series, 0, "errors_extended"), /extended interval/);
  delete series.bucket_ms;
  assert.match(dashboard.intervalTitle(series, 0, "requests_extended"), /^Observed /);
  assert.doesNotMatch(dashboard.intervalTitle(series, 0, "requests_extended"), /extended interval/);
  assert.match(dashboard.intervalTitle(series, 1, "latency_extended"), / \(extended interval\)$/);
  const [originalDocument, originalChart] = [global.document, global.Chart];
  global.document = dashboardDocument();
  global.Chart = class { constructor(_canvas, config) { this.data = config.data; this.options = config.options; } };
  try {
    dashboard.buildCharts();
    for (const [name, field] of [["requests", "requests_extended"], ["errors", "errors_extended"], ["latency", "latency_extended"]]) {
      const chart = dashboard.state.charts[name];
      chart.$series = { points: [{ timestamp: "2026-12-18T14:00:00Z" }, { timestamp: "2026-12-18T14:02:00Z", [field]: true }] };
      const { title, afterBody } = chart.options.plugins.tooltip.callbacks;
      const items = [{ chart, dataIndex: 1 }];
      assert.match(title(items), / \(extended interval\)$/);
      assert.deepEqual(afterBody(items), ["Values may include activity", "from before the displayed interval."]);
      chart.$series.points[0][field] = true;
      const first = [{ chart, dataIndex: 0 }];
      assert.match(title(first), /^Observed /);
      assert.deepEqual(afterBody(first), []);
    }
  } finally {
    [global.document, global.Chart] = [originalDocument, originalChart];
  }
});

test("tooltip skips absent points and falls back to observation time for invalid metadata", () => {
  assert.equal(dashboard.intervalTitle(undefined, 0), "");
  assert.equal(dashboard.intervalTitle({ points: [{ timestamp: "invalid" }] }, 0), "");
  const points = [{ timestamp: "2026-12-18T14:00Z" }];
  for (const bucket_ms of [undefined, -1, "300000", 300000]) {
    assert.match(dashboard.intervalTitle({ points, bucket_ms }, 0), /^Observed /);
  }
});

test("bucket titles distinguish both offsets across spring and fall clock changes", () => {
  const original = process.env.TZ;
  try {
    process.env.TZ = "America/Los_Angeles";
    for (const [timestamp, offsets] of [
      ["2026-03-08T08:00:00Z", /GMT-8.*GMT-7/],
      ["2026-11-01T08:00:00Z", /GMT-7.*GMT-8/]
    ]) {
      const series = { points: [{ timestamp }], bucket_ms: 7200000, end: timestamp.slice(0, 10) + "T10:00:00Z" };
      assert.match(dashboard.intervalTitle(series, 0), offsets);
    }
  } finally {
    if (original === undefined) delete process.env.TZ;
    else process.env.TZ = original;
  }
});

test("targetTypeHelp describes the Spring Actuator integration", () => {
  assert.equal(
    dashboard.targetTypeHelp("spring"),
    "Collects Spring Boot metrics and health from Actuator."
  );
});

test("targetTypeHelp describes the StatLite Metrics application format", () => {
  assert.equal(
    dashboard.targetTypeHelp("statlite-metrics"),
    "Monitors an app that exposes metrics in StatLite’s standard format."
  );
});

test("targetTypeHelp describes the Quarkus metrics endpoint", () => {
  assert.equal(
    dashboard.targetTypeHelp("quarkus"),
    "Collects Quarkus metrics and reports application health when available."
  );
});

test("targetTypeHelp describes the Micronaut metrics endpoint and optional health", () => {
  assert.equal(
    dashboard.targetTypeHelp("micronaut"),
    "Collects Micronaut metrics and reports application health when available."
  );
});

test("runtimeHelp describes integration-dependent CPU and runtime memory", () => {
  const expected = "CPU usage and runtime memory reported by the target. Their exact measurements depend on the integration and may differ from OS process CPU and total process memory.";
  assert.equal(dashboard.runtimeHelp(), expected);
});

test("periodic refresh keeps charts for a transient empty series", () => {
  dashboard.state.renderedSeriesQuery = "?target=app&range=1h";

  assert.equal(dashboard.shouldRenderSeries("?target=app&range=1h", { points: [] }), false);
  assert.equal(dashboard.shouldRenderSeries("?target=app&range=7d", { points: [] }), true);
  assert.equal(dashboard.shouldRenderSeries("?target=app&range=1h", { points: [{}] }), true);
});

test("range selection synchronizes visual and accessible state", () => {
  const originalDocument = global.document;
  const buttons = [rangeButton("1h"), rangeButton("24h"), rangeButton("7d"), rangeButton("30d"), rangeButton("90d")];
  global.document = { querySelectorAll: () => buttons };
  dashboard.state.range = "90d";

  try {
    dashboard.renderRangeSelection();
    assert.deepEqual(buttons.map((button) => button.active), [false, false, false, false, true]);
    assert.deepEqual(buttons.map((button) => button.attributes["aria-pressed"]), ["false", "false", "false", "false", "true"]);
  } finally {
    global.document = originalDocument;
  }
});

test("startup refresh retries quickly until a successful poll and a usable point appears", () => {
  dashboard.state.target = "alpha";
  const successful = { selected_target: { name: "alpha" }, monitor: { last_successful_poll_at: "2026-08-18T12:00:00Z" } };

  assert.equal(dashboard.nextRefreshDelay({ selected_target: { name: "alpha" }, monitor: {} }, 1001), 1500);
  assert.equal(dashboard.nextRefreshDelay(successful, 1001), 1500);
  assert.equal(dashboard.nextRefreshDelay({ ...successful, latest_point: { requests: 1 } }, 1001), 30000);
});

test("process gauges do not end fast refresh for an HTTP counter baseline", () => {
  const summary = {
    selected_target: { name: "alpha" },
    monitor: { last_successful_poll_at: "2026-08-18T12:00:00Z" },
    latest: { result: { samples: [
      { key: "http_requests_total", kind: "counter", value: 10 },
      { key: "process_cpu_usage", kind: "gauge", value: 0.1 }
    ] } }
  };
  summary.latest_point = { requests: null, process_cpu_usage: 0.1 };
  assert.equal(dashboard.nextRefreshDelay(summary, 1001), 1500);
  summary.latest_point.requests = 2;
  assert.equal(dashboard.nextRefreshDelay(summary, 1001), 30000);
});

test("counter readiness requires a point from the current application run", () => {
  const summary = {
    monitor: { last_successful_poll_at: "2026-08-18T12:00:00Z" },
    latest: { app_run_id: 2, result: { samples: [{ key: "http_requests_total", kind: "counter" }] } },
    latest_point: { app_run_id: 1, requests: 3 }
  };
  assert.equal(dashboard.nextRefreshDelay(summary, 1001), 1500);
  summary.latest_point.app_run_id = 2;
  assert.equal(dashboard.nextRefreshDelay(summary, 1001), 30000);
});

test("gauge-only targets are ready when their latest point appears", () => {
  const summary = {
    monitor: { last_successful_poll_at: "2026-08-18T12:00:00Z" },
    latest_point: { process_cpu_usage: 0.1 }
  };
  assert.equal(dashboard.nextRefreshDelay(summary, 1001), 30000);
});

test("startup refresh falls back to the normal cadence after its bounded window", () => {
  dashboard.state.target = "alpha";
  dashboard.state.startupRefreshStartedAtByTarget.alpha = 1000;

  assert.equal(dashboard.nextRefreshDelay({ selected_target: { name: "alpha" }, monitor: {} }, 11000), 30000);
});

test("a newly selected target gets its own startup retry window", () => {
  dashboard.state.target = "beta";
  dashboard.state.startupRefreshStartedAtByTarget.alpha = 1000;

  assert.equal(dashboard.nextRefreshDelay({ selected_target: { name: "beta" }, monitor: {} }, 11000), 1500);
});

test("detectCapabilities keeps sparse memory but requires a valid disk pair", () => {
  const sparseMemory = dashboard.detectCapabilities([{ host_memory_used_bytes: 10 }]);
  assert.equal(sparseMemory.host, true);
  assert.equal(sparseMemory.hostMemory, true);
  assert.equal(sparseMemory.hostDisk, false);

  const diskWithoutPercentage = dashboard.detectCapabilities([{
    host_disk_used_bytes: 10,
    host_disk_total_bytes: 20
  }]);
  assert.equal(diskWithoutPercentage.hostDisk, true);

  assert.equal(dashboard.validDiskPoint({
    host_disk_used_bytes: 10,
    host_disk_total_bytes: 20
  }), true);
  assert.equal(dashboard.validDiskPoint({
    host_disk_used_bytes: 30,
    host_disk_total_bytes: 20
  }), false);
});

test("capability detection resets for a target without metrics", () => {
  assert.equal(dashboard.detectCapabilities([{ host_cpu_usage: 0.25 }]).host, true);
  assert.deepEqual(dashboard.detectCapabilities([]), {
    requests: false,
    errors: false,
    latency: false,
    process: false,
    hostCPU: false,
    hostMemory: false,
    hostDisk: false,
    application: false,
    host: false
  });
});

test("dashboard displays embedded host fields with application data", () => {
  const embeddedHost = dashboard.detectCapabilities([{
    requests: 3,
    host_memory_used_bytes: 30,
    host_memory_total_bytes: 100
  }]);
  assert.equal(embeddedHost.application, true);
  assert.equal(embeddedHost.host, true);
  assert.equal(embeddedHost.hostMemory, true);
});

test("formatters reject non-finite inputs and show the current disk observation", () => {
  assert.equal(dashboard.formatValue(Infinity, "percent"), "Unknown");
  assert.equal(dashboard.formatValue(34, "ms"), "34 ms");
  assert.equal(dashboard.formatBytes(NaN), "Unknown");
  assert.equal(dashboard.formatCurrentResource(null, "Disk"), "No data");
  assert.equal(dashboard.formatCurrentResource({ used_bytes: 30, total_bytes: 60, usage: 0.5 }, "Disk"), "Disk — 30 B / 60 B · 50.0%");
});

test("chart lines hide routine markers while preserving hover and dashed capacity lines", () => {
  const originalDocument = global.document;
  const originalChart = global.Chart;
  global.document = dashboardDocument();
  global.Chart = class { constructor(_canvas, config) { this.data = config.data; this.options = config.options; } };

  try {
    dashboard.buildCharts();
    assert.equal(dashboard.state.charts.requests.options.plugins.tooltip.callbacks.title([]), "");
    for (const chart of Object.values(dashboard.state.charts)) {
      assert.equal(chart.options.animation, false);
      assert.equal(chart.options.interaction.mode, "index");
      assert.equal(chart.options.interaction.intersect, false);
      assert.equal(typeof chart.options.plugins.tooltip.callbacks.label, "function");
      for (const dataset of chart.data.datasets) {
        assert.equal(dataset.spanGaps, false);
        assert.equal(dataset.pointRadius, 0);
        assert.equal(dataset.pointHitRadius, 8);
        assert.ok(dataset.pointHoverRadius >= 4);
        if (dataset.borderDash) {
          assert.deepEqual(dataset.borderDash, [5, 4]);
          assert.equal(dataset.borderWidth, 1);
        } else {
          assert.equal(dataset.borderWidth, 2);
        }
      }
    }
  } finally {
    global.document = originalDocument;
    global.Chart = originalChart;
  }
});

test("isolated chart values remain visible across gaps and on capacity series", () => {
  const chart = { data: { labels: [], datasets: [{ data: [], pointRadius: 0 }, { data: [], pointRadius: 0, borderDash: [5, 4] }] }, update() {} };
  dashboard.updateChart(chart, ["a"], [[3], [10]]);
  assert.deepEqual(chart.data.datasets[0].pointRadius, [3]);
  assert.deepEqual(chart.data.datasets[1].pointRadius, [3]);

  dashboard.updateChart(chart, ["a", "b", "c"], [[3, null, 5], [10, null, 10]]);
  assert.deepEqual(chart.data.datasets[0].pointRadius, [3, 0, 3]);
  assert.deepEqual(chart.data.datasets[1].pointRadius, [3, 0, 3]);

  dashboard.updateChart(chart, ["a", "b", "c", "d"], [[3, 5, null, 7], [10, 10, 10, 10]]);
  assert.deepEqual(chart.data.datasets[0].pointRadius, [0, 0, 0, 3]);
  assert.equal(chart.data.datasets[1].pointRadius, 0);
});

test("renderPollStatus shows failed and successful polls with prior-success context", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;

  try {
    dashboard.renderPollStatus({
      last_poll_at: "2026-07-29T17:42:00Z",
      last_successful_poll_at: "2026-07-29T17:40:00Z",
      consecutive_poll_failures: 1,
      last_poll_error_summary: "fetching statlite metrics: connection refused"
    });
    const failed = document.getElementById("poll-status-state");
    const failedTime = document.getElementById("poll-status-time");
    const error = document.getElementById("poll-error");
    const lastSuccess = document.getElementById("poll-last-success");
    assert.equal(failed.textContent, "Failed");
    assert.match(failed.className, /bad/);
    assert.match(failedTime.textContent, /\S/);
    assert.doesNotMatch(failedTime.textContent, /·/);
    assert.equal(error.textContent, "fetching statlite metrics: connection refused");
    assert.equal(error.hidden, false);
    assert.equal(error.title, error.textContent);
    assert.match(lastSuccess.textContent, /^Last success: /);
    assert.equal(lastSuccess.hidden, false);

    dashboard.renderPollStatus({ last_poll_at: "2026-07-29T17:45:00Z" });
    assert.equal(failed.textContent, "Successful");
    assert.match(failed.className, /ok/);
    assert.match(failedTime.textContent, /\S/);
    assert.doesNotMatch(failedTime.textContent, /·/);
    assert.equal(error.hidden, true);
    assert.equal(lastSuccess.hidden, true);

    dashboard.renderPollStatus({ last_poll_at: "2026-07-29T17:46:00Z", consecutive_poll_failures: 1 });
    assert.equal(lastSuccess.textContent, "No successful poll yet");
    assert.equal(lastSuccess.hidden, false);

    dashboard.renderPollStatus({});
    assert.equal(failed.textContent, "Not yet polled");
    assert.equal(failedTime.textContent, "");
    assert.doesNotMatch(failed.className, /ok|bad/);
    assert.equal(lastSuccess.hidden, true);
  } finally {
    global.document = originalDocument;
  }
});

test("renderError replaces stale App status explanation and accessibility metadata", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;

  try {
    dashboard.renderApplicationStatus(dashboard.targetPresentation(targetSummary("UP", "ok")));
    dashboard.renderError(new Error("summary unavailable"));

    const status = document.getElementById("app-status");
    const tooltip = document.getElementById("app-status-tooltip");
    assert.equal(status.innerHTML, '<span class="pill bad">API error</span>');
    assert.equal(status.title, "App status unavailable because the dashboard API request failed.");
    assert.equal(status.attributes["aria-label"], status.title);
    assert.equal(tooltip.textContent, status.title);
    assert.doesNotMatch(tooltip.textContent, /positive health/);
  } finally {
    global.document = originalDocument;
  }
});

test("targetPresentation separates authoritative health from reporting", () => {
  const cases = [
    {
      name: "explicit UP",
      target: targetSummary("UP", "ok"),
      want: { label: "UP", tone: "ok", reportingState: "Reporting", reporting: true, selectorSuffix: "🟢 UP" }
    },
    {
      name: "explicit OK",
      target: targetSummary("OK", "ok"),
      want: { label: "UP", tone: "ok", reportingState: "Reporting", reporting: true, selectorSuffix: "🟢 UP" }
    },
    {
      name: "explicit DOWN",
      target: targetSummary("DOWN", "ok"),
      want: { label: "Unhealthy", tone: "bad", reportingState: "Reporting", reporting: true, selectorSuffix: "🔴 Unhealthy (DOWN)" }
    },
    {
      name: "explicit ERROR during failed collection",
      target: targetSummary("ERROR", "error"),
      want: { label: "DOWN", tone: "bad", reportingState: "Unavailable", reporting: false, selectorSuffix: "🔴 DOWN" }
    },
    {
      name: "failed collection overrides previously reported UP",
      target: targetSummary("UP", "error"),
      want: { label: "DOWN", tone: "bad", reportingState: "Unavailable", reporting: false, selectorSuffix: "🔴 DOWN" }
    },
    {
      name: "explicit OUT_OF_SERVICE",
      target: targetSummary("OUT_OF_SERVICE", "ok"),
      want: { label: "Unhealthy", tone: "bad", reportingState: "Reporting", reporting: true, selectorSuffix: "🔴 Unhealthy (OUT_OF_SERVICE)" }
    },
    {
      name: "unusual authoritative value",
      target: targetSummary("DEGRADED", "ok"),
      want: { label: "DEGRADED", tone: "warn", reportingState: "Reporting", reporting: true, selectorSuffix: "⚪ DEGRADED" }
    },
    {
      name: "metrics-only success",
      target: targetSummary("", "ok"),
      want: { label: "UP", tone: "ok", reportingState: "Reporting", reporting: true, selectorSuffix: "🟢 UP" }
    },
    {
      name: "metrics-only failure",
      target: targetSummary("", "error"),
      want: { label: "DOWN", tone: "bad", reportingState: "Unavailable", reporting: false, selectorSuffix: "🔴 DOWN" }
    },
    {
      name: "monitor failure overrides stale successful latest state",
      target: targetSummary("", "ok", 1),
      want: { label: "DOWN", tone: "bad", reportingState: "Unavailable", reporting: false, selectorSuffix: "🔴 DOWN" }
    },
    {
      name: "before first poll",
      target: {},
      want: { label: "Not reporting", tone: "warn", reportingState: "Not reporting", reporting: false, selectorSuffix: "⚪ Not reporting" }
    }
  ];

  cases.forEach(({ name, target, want }) => {
    const originalHealth = target.latest && target.latest.result.health_status;
    const got = dashboard.targetPresentation(target);
    assert.deepEqual(
      {
        label: got.label,
        tone: got.tone,
        reportingState: got.reportingState,
        reporting: got.reporting,
        selectorSuffix: got.selectorSuffix
      },
      want,
      name
    );
    assert.match(got.accessibleLabel, new RegExp(got.reportingState, "i"), name);
    if (target.latest) assert.equal(target.latest.result.health_status, originalHealth, name);
  });
});

test("targetPresentation trims health and normalizes health and poll status case", () => {
  const healthy = dashboard.targetPresentation(targetSummary("  up  ", " OK "));
  assert.equal(healthy.label, "UP");
  assert.equal(healthy.reporting, true);
  assert.equal(healthy.rawHealth, "up");

  const unhealthy = dashboard.targetPresentation(targetSummary(" out_of_service ", "Ok"));
  assert.equal(unhealthy.label, "Unhealthy");
  assert.match(unhealthy.accessibleLabel, /out_of_service/);

  const whitespaceOnly = dashboard.targetPresentation(targetSummary("  ", "ok"));
  assert.equal(whitespaceOnly.label, "UP");
  assert.equal(whitespaceOnly.authoritativeHealth, false);
});

test("app status card keeps one value line and explains its source in the help tooltip", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;

  try {
    dashboard.renderApplicationStatus(dashboard.targetPresentation(targetSummary("", "ok")));
    assert.match(document.getElementById("app-status").innerHTML, />UP</);
    assert.equal(document.getElementById("app-status-tooltip").textContent, "No explicit application health signal is available. UP is based on successful metrics collection.");

    dashboard.renderApplicationStatus(dashboard.targetPresentation(targetSummary("OK", "ok")));
    assert.match(document.getElementById("app-status").innerHTML, />UP</);
    assert.equal(document.getElementById("app-status-tooltip").textContent, "UP means the application reported positive health. Collection status: Reporting.");
    assert.doesNotMatch(document.getElementById("app-status").attributes["aria-label"], /OK/);

    dashboard.renderApplicationStatus(dashboard.targetPresentation(targetSummary("DOWN", "ok")));
    assert.match(document.getElementById("app-status").innerHTML, />Unhealthy</);
    assert.equal(document.getElementById("app-status-tooltip").textContent, "Application reported DOWN, shown as Unhealthy. Collection status: Reporting.");
    assert.match(document.getElementById("app-status").attributes["aria-label"], /App status: Unhealthy.*DOWN.*Reporting/);

    dashboard.renderApplicationStatus(dashboard.targetPresentation(targetSummary("DEGRADED", "ok")));
    assert.match(document.getElementById("app-status").innerHTML, />DEGRADED</);
    assert.equal(document.getElementById("app-status-tooltip").textContent, "Application reported DEGRADED. Collection status: Reporting.");

    dashboard.renderApplicationStatus(dashboard.targetPresentation(targetSummary("UP", "error")));
    assert.match(document.getElementById("app-status").innerHTML, />DOWN</);
    assert.equal(document.getElementById("app-status-tooltip").textContent, "StatLite cannot currently collect from the application. Last reported application health: UP.");
  } finally {
    global.document = originalDocument;
  }
});

test("Spring dashboard tracks health failures and recovery independently of poll success", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;
  const warning = { severity: "warning", type: "health_fetch_failed" };
  const steps = [
    { health: "UP", events: null, state: "ok", label: "UP", tone: "ok", poll: "Successful" },
    { health: undefined, events: [warning], state: "ok", label: "Health unknown", tone: "neutral", poll: "Successful" },
    { health: "UP", events: null, state: "ok", label: "UP", tone: "ok", poll: "Successful" },
    { health: undefined, events: [warning], state: "error", label: "DOWN", tone: "bad", poll: "Failed" }
  ];
  try {
    for (const { health, events, state, label, tone, poll } of steps) {
      const metadata = { name: "app", type: "spring" };
      const target = targetSummary(health, state, state === "error" ? 1 : 0);
      target.metadata = metadata;
      target.latest.result.events = events;
      target.status.last_poll_at = "2026-11-18T16:00:00Z";
      dashboard.renderSummary({
        selected_target: metadata,
        targets: [target],
        latest: target.latest,
        monitor: target.status
      });

      const appStatus = document.getElementById("app-status");
      assert.equal(appStatus.innerHTML, '<span class="pill ' + tone + '">' + label + '</span>');
      assert.equal(document.getElementById("target-status").className, "target-status " + tone);
      assert.equal(document.getElementById("poll-status-state").textContent, poll);
      assert.equal(document.getElementById("footer-reporting").textContent, poll === "Failed" ? "0" : "1");
      if (tone === "neutral") {
        assert.match(appStatus.attributes["aria-label"], /Health unknown.*Actuator health.*Reporting/);
        assert.match(document.getElementById("app-status-tooltip").textContent, /collected metrics.*Actuator health/);
        assert.equal(dashboard.targetPresentation(target).selectorSuffix, "⚪ Health unknown");
      } else if (health === "UP") {
        assert.equal(document.getElementById("app-status-tooltip").textContent,
          "UP means the application reported positive health. Collection status: Reporting.");
        assert.equal(appStatus.attributes["aria-label"],
          "App status: UP based on application-reported health; reporting status: Reporting");
      }
    }
  } finally {
    global.document = originalDocument;
  }
});

test("an optional health warning preserves metrics-derived UP", () => {
  const target = targetSummary(undefined, "ok");
  target.metadata = { type: "quarkus" };
  target.latest.result.events = [{ severity: "warning", type: "health_fetch_failed" }];
  assert.equal(dashboard.targetPresentation(target).label, "UP");
});

test("database health reports an absent signal as Not reported", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;

  try {
    dashboard.renderDatabaseHealth("");
    assert.match(document.getElementById("db-health").innerHTML, />Not reported</);
    assert.equal(document.getElementById("db-health").title, "Database health was not reported by this integration.");
    assert.equal(document.getElementById("db-health").attributes["aria-label"], "Database health was not reported by this integration.");
  } finally {
    global.document = originalDocument;
  }
});

test("database health uses neutral styling for an absent signal", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;

  try {
    dashboard.renderDatabaseHealth("");
    assert.match(document.getElementById("db-health").innerHTML, /class="pill neutral"/);
    assert.doesNotMatch(document.getElementById("db-health").innerHTML, /class="pill (?:warn|bad)"/);
  } finally {
    global.document = originalDocument;
  }
});

test("database health keeps reported states and their tones", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;

  try {
    for (const [status, tone] of [["UP", "ok"], ["OK", "ok"], ["DEGRADED", "warn"], ["DOWN", "bad"], ["OUT_OF_SERVICE", "bad"]]) {
      dashboard.renderDatabaseHealth(status);
      assert.match(document.getElementById("db-health").innerHTML, new RegExp('class="pill ' + tone + '">' + status + '<'));
      assert.equal(document.getElementById("db-health").attributes["aria-label"], "Database health reported by the target: " + status);
    }
  } finally {
    global.document = originalDocument;
  }
});

test("target context uses the shared presentation for one selected target", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;
  const targets = [{
    metadata: { name: "api", endpoint: "http://api", type: "quarkus" },
    ...targetSummary("", "ok")
  }];

  try {
    dashboard.renderTargetContext(targets, targets[0].metadata);
    assert.equal(document.getElementById("target-select").value, "api");
    assert.match(document.getElementById("target-status").className, /ok/);
    assert.match(document.getElementById("target-status").attributes["aria-label"], /App status: UP based on successful metrics collection/i);
    assert.equal(document.getElementById("target-select").children[0].textContent, "24-Hour Overview");
  } finally {
    global.document = originalDocument;
  }
});

test("picker returns only target options in configuration order, even with an overview namesake", t => {
  const originalDocument = global.document;
  global.document = dashboardDocument();
  t.after(() => { global.document = originalDocument; });
  const select = document.getElementById("target-select");
  const names = ["payments", "24-Hour Overview", "gateway"];
  const targets = views.picker(select, names, names[1]);
  const options = select.children.filter(child => child.tagName === "OPTION");
  const [overview, ...targetOptions] = options;
  assert.equal(overview.value, "");
  assert.equal(overview.textContent, "24-Hour Overview");
  assert.equal(overview.selected, false);
  assert.deepEqual(targets.map(option => option.value), names);
  assert.deepEqual(targets.map(option => option.selected), [false, true, false]);
  assert.equal(targetOptions.length, targets.length);
  targets.forEach((option, i) => assert.equal(option, targetOptions[i]));
});

test("target selector distinguishes reporting, unavailable, and unhealthy targets", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;
  const targets = [
    { metadata: { name: "metrics" }, ...targetSummary("", "ok") },
    { metadata: { name: "offline" }, ...targetSummary("", "error") },
    { metadata: { name: "unhealthy" }, ...targetSummary("DOWN", "ok") },
    { metadata: { name: "new" } }
  ];

  try {
    dashboard.renderTargetContext(targets, { name: "unhealthy" });
    const options = document.getElementById("target-select").children
      .filter(child => child.tagName === "OPTION" && child.value !== "");
    assert.deepEqual(options.map(option => option.textContent), [
      "metrics  🟢 UP",
      "offline  🔴 DOWN",
      "unhealthy  🔴 Unhealthy (DOWN)",
      "new  ⚪ Not reporting"
    ]);
    assert.match(document.getElementById("target-status").attributes["aria-label"], /App status: Unhealthy based on application-reported health \(DOWN\).*Reporting/);
  } finally {
    global.document = originalDocument;
  }
});

test("footer summary counts reporting independently from application health", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;

  try {
    dashboard.renderFooterSummary([
      targetSummary("UP", "ok"),
      targetSummary("DOWN", "ok"),
      targetSummary("DEGRADED", "ok"),
      targetSummary("", "error"),
      {}
    ], new Date("2026-09-02T12:34:56"));

    assert.equal(document.getElementById("footer-targets").textContent, "5");
    assert.equal(document.getElementById("footer-reporting").textContent, "3");
    assert.match(document.getElementById("footer-refresh").textContent, /12:34:56/);
    const interval = document.getElementById("footer-poll-interval");
    const separator = document.getElementById("footer-poll-interval-separator");
    assert.equal(interval.hidden, true);
    assert.equal(separator.hidden, true);

    document.getElementById("dashboard").dataset = { pollingInterval: "45s" };
    dashboard.renderFooterSummary([]);
    assert.equal(interval.textContent, "Poll interval: 45s");
    assert.equal(interval.hidden, false);
    assert.equal(separator.hidden, false);
  } finally {
    global.document = originalDocument;
  }
});

test("three identical events are folded across interleaved failures", () => {
  const first = { timestamp: "2026-09-02T10:57:46Z", severity: "error", type: "metrics_fetch_failed", message: "connection refused" };
  const second = { ...first, timestamp: "2026-09-02T10:57:16Z" };
  const third = { ...first, timestamp: "2026-09-02T10:56:46Z" };
  const warning = { timestamp: "2026-09-02T10:56:16Z", severity: "warning", type: "health_fetch_failed", message: "connection refused" };
  const warning2 = { ...warning, timestamp: "2026-09-02T10:55:46Z" };
  const warning3 = { ...warning, timestamp: "2026-09-02T10:55:16Z" };

  assert.deepEqual(dashboard.foldRepeatedEvents([first, warning, second, warning2, third, warning3]), [
    [first, second, third],
    [warning, warning2, warning3]
  ]);
});

test("one or two identical events remain in chronological order", () => {
  const first = { severity: "error", type: "metrics_fetch_failed", message: "connection refused" };
  const warning = { severity: "warning", type: "health_fetch_failed", message: "connection refused" };
  const second = { ...first };

  assert.deepEqual(dashboard.foldRepeatedEvents([first, warning, second]), [[first], [warning], [second]]);
});

test("event folding includes metric keys in event identity", () => {
  const first = { severity: "warning", type: "metric_warning", metric_key: "cpu", message: "missing" };
  const second = { ...first, metric_key: "memory" };

  assert.deepEqual(dashboard.foldRepeatedEvents([first, second, first]), [[first], [second], [first]]);
});

test("open event groups are retained by event identity before rerendering", () => {
  const root = {
    querySelectorAll(selector) {
      assert.equal(selector, ".event-group[open]");
      return [
        { dataset: { eventKey: "metrics-error" } },
        { dataset: { eventKey: "health-error" } }
      ];
    }
  };

  assert.deepEqual([...dashboard.openEventGroupKeys(root)], ["metrics-error", "health-error"]);
});

test("renderSeries applies capability visibility with a minimal DOM stub", () => {
  const elements = new Map();
  const document = {
    getElementById(id) {
      if (!elements.has(id)) elements.set(id, { hidden: false, textContent: "" });
      return elements.get(id);
    }
  };
  const originalDocument = global.document;
  global.document = document;
  dashboard.state.charts = chartStubs();

  try {
    dashboard.renderSeries({ points: [{ host_memory_used_bytes: 10, process_cpu_usage: 0.25, average_latency_seconds: 0.034 }] });
    assert.equal(document.getElementById("host-section").hidden, false);
    assert.equal(document.getElementById("host-runtime-chart-card").hidden, false);
    assert.equal(document.getElementById("host-disk-chart-card").hidden, true);
    assert.deepEqual(dashboard.state.charts.runtime.data.datasets[1].data, [25]);
    assert.deepEqual(dashboard.state.charts.latency.data.datasets[0].data, [34]);

    dashboard.renderSeries({ points: [{ process_cpu_usage: 0.25 }] });
    assert.equal(document.getElementById("application-section").hidden, true);
    assert.equal(document.getElementById("process-section").hidden, false);
    assert.equal(dashboard.detectCapabilities([{ process_cpu_usage: 0.25 }]).application, false);

    dashboard.renderSeries({ points: [] });
    assert.equal(document.getElementById("host-section").hidden, true);
    assert.equal(document.getElementById("process-section").hidden, true);
  } finally {
    global.document = originalDocument;
  }
});

test("chart ticks follow the selected range and leave invalid timestamps blank", () => {
  const originalDocument = global.document;
  const { range, charts } = dashboard.state;
  global.document = dashboardDocument();
  dashboard.state.charts = chartStubs();
  const timestamp = "2026-09-01T12:34:56Z";
  const date = new Date(timestamp);
  const short = date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  const long = date.toLocaleString([], { month: "short", day: "2-digit", hour: "2-digit" });
  try {
    for (const [range, expected] of Object.entries({ "1h": short, "24h": short, "7d": long, "30d": long, "90d": long })) {
      dashboard.state.range = range;
      dashboard.renderSeries({ points: [{ timestamp }, { timestamp: "invalid" }] });
      assert.deepEqual(dashboard.state.charts.requests.data.labels, [expected, ""]);
    }
  } finally {
    Object.assign(dashboard.state, { range, charts });
    global.document = originalDocument;
  }
});

test("request and error tooltips distinguish configured and nominal intervals", () => {
  const originalDocument = global.document;
  global.document = dashboardDocument();
  dashboard.state.charts = chartStubs();
  const settings = { pollingInterval: "45s", rawSeries: "false" };
  document.getElementById("dashboard").dataset = settings;

  try {
    const intervalLabels = {
      "1h": "since previous poll (45s configured interval)",
      "24h": "(5 min nominal interval)",
      "7d": "(30 min nominal interval)",
      "30d": "(2h nominal interval)",
      "90d": "(6h nominal interval)"
    };
    for (const [range, label] of Object.entries(intervalLabels)) {
      dashboard.state.range = range;
      dashboard.renderSeries({ points: [] });
      for (const id of ["requests-interval", "errors-interval"]) {
        assert.ok(document.getElementById(id).textContent.endsWith(label + "."));
      }
    }
  } finally {
    global.document = originalDocument;
  }
});

test("stale refresh responses cannot replace the current target", async () => {
  const originalDocument = global.document;
  const originalFetch = global.fetch;
  const originalAbortController = global.AbortController;
  const originalWindow = global.window;
  const pending = [];
  let browserURL;
  global.document = dashboardDocument();
  global.window = {
    location: { search: "?extra=keep", pathname: "/" },
    history: { replaceState(_, title, url) { browserURL = url; } }
  };
  global.fetch = (path, options) => new Promise((resolve) => pending.push({ path, resolve, signal: options.signal }));
  global.AbortController = class {
    constructor() { this.signal = { aborted: false }; }
    abort() { this.signal.aborted = true; }
  };
  dashboard.state.charts = chartStubs();
  dashboard.state.target = "alpha";
  dashboard.state.range = "1h";
  dashboard.state.currentRequest = null;
  dashboard.state.historyRequest = null;
  dashboard.state.historyDue = 0;
  dashboard.state.selectionQuery = "";

  try {
    dashboard.state.target = "stale";
    const staleCurrent = dashboard.refresh();
    dashboard.state.target = "alpha";
    const first = dashboard.refresh();
    const superseded = pending.splice(0, 2);
    assert.ok(superseded.every(request => request.signal.aborted));
    resolveCurrent(superseded, "stale");
    await staleCurrent;
    assert.equal(dashboard.state.target, "alpha");
    resolveCurrent(pending.slice(0, 2), "alpha");
    await new Promise(setImmediate);
    const oldHistory = pending[2];
    assert.equal(browserURL, "/?extra=keep&target=alpha&range=1h");
    assert.doesNotMatch(oldHistory.path, /extra=/);
    assert.match(oldHistory.path, /series.*target=alpha&range=1h/);
    dashboard.state.target = "beta";
    dashboard.state.range = "7d";
    const second = dashboard.refresh();
    assert.equal(oldHistory.signal.aborted, true);
    assert.match(pending[3].path, /target=beta&range=7d/);
    resolveCurrent(pending.slice(3, 5), "beta");
    await new Promise(setImmediate);
    resolveResponse(pending[5], { points: [{ requests: 2 }] });
    await second;
    resolveResponse(oldHistory, { points: [{ requests: 9 }] });
    await first;
    assert.deepEqual(dashboard.state.charts.requests.data.datasets[0].data, [2]);
    assert.equal(dashboard.state.target, "beta");
  } finally {
    global.document = originalDocument;
    global.fetch = originalFetch;
    global.AbortController = originalAbortController;
    global.window = originalWindow;
  }
});

function attentionWarning(target = "alpha") {
  return {
    target,
    conditions: [{
      check: "http_5xx_rate", rate: .12, threshold: .10, errors: 12, requests: 100,
      start: "2026-11-20T12:00:00Z", end: "2026-11-20T12:10:00Z", covered_seconds: 300
    }]
  };
}

test("Attention dismissal survives unknown evidence and rearms only on a confirmed clear", (t) => {
  const document = dashboardDocument();
  const originalDocument = global.document;
  global.document = document;
  t.after(() => { global.document = originalDocument; });
  dashboard.state.attentionTarget = "alpha";
  const strip = document.getElementById("attention-strip");
  const render = (result) => dashboard.renderAttention("alpha", result);

  const warning = attentionWarning();
  render(warning);
  assert.equal(strip.hidden, false);
  assert.equal(document.getElementById("attention-rate").textContent, "12% 5xx");
  assert.equal(document.getElementById("attention-counts").textContent, " (12 of 100 requests) over 10 min");
  const details = document.getElementById("attention-details").textContent;
  const formattedEnd = new Date(warning.conditions[0].end).toLocaleString([], {
    month: "short", day: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit"
  });
  assert.equal(details, `Threshold: 10% · Coverage: 5/10 min · Window ending: ${formattedEnd}`);
  dashboard.dismissAttention();
  assert.equal(strip.hidden, true);
  for (const response of [{ target: "alpha", conditions: [] }, { conditions: [] }, null]) {
    render(response);
    render(attentionWarning());
    assert.equal(strip.hidden, true);
  }
  render({ target: "beta", conditions: [], cleared_checks: ["http_5xx_rate"] });
  render(attentionWarning());
  assert.equal(strip.hidden, true);
  render({ target: "alpha", conditions: [], cleared_checks: ["http_5xx_rate"] });
  render(attentionWarning());
  assert.equal(strip.hidden, false);
});

test("dashboard initializes Attention from its markup and refreshes it with current status", async (t) => {
  const previous = { document: global.document, window: global.window, fetch: global.fetch, Chart: global.Chart };
  const pending = [];
  const timers = [];
  const document = dashboardDocument();
  let failDashboard = false;
  Object.assign(global, {
    document,
    window: { location: { search: "?target=alpha", pathname: "/" }, addEventListener() {}, history: { pushState() {}, replaceState() {} } },
    Chart: class {
      constructor(_canvas, config) { this.data = config.data; this.options = config.options; }
      update() {}
    },
    fetch(path, options) {
      if (path.startsWith("/api/attention")) {
        return new Promise((resolve, reject) => pending.push({ path, resolve, reject, signal: options.signal }));
      }
      if (failDashboard) return Promise.reject(new Error("dashboard endpoint failed"));
      const target = new URL(path, "http://test").searchParams.get("target");
      const payload = path.startsWith("/api/summary") ? {
        selected_target: { name: target }, targets: [], latest: {},
        latest_point: { requests: 1 }, monitor: { last_successful_poll_at: "2026-11-20T12:10:00Z" }
      } : path.startsWith("/api/series") ? { points: [{ timestamp: "2026-11-20T12:10:00Z", requests: 1 }] } : [];
      return Promise.resolve({ ok: true, json: async () => payload });
    }
  });
  t.after(() => Object.assign(global, previous));
  const setTimer = t.mock.method(global, "setTimeout", (callback, delay) => timers.push({ callback, delay }));
  t.mock.method(global, "clearTimeout", () => {});
  dashboard.initDashboard();
  await new Promise(setImmediate);
  assert.equal(timers[0].delay, 30000, document.getElementById("latest-json").textContent);
  assert.equal(setTimer.mock.callCount(), 1);
  assert.equal(pending[0].path, "/api/attention?target=alpha");

  // Range changes preserve the pending request and accept its response.
  dashboard.state.range = "24h";
  await dashboard.refresh(false);
  assert.equal(pending.length, 1);
  assert.equal(pending[0].signal.aborted, false);
  const strip = document.getElementById("attention-strip");
  const respond = async (request, payload) => {
    request.resolve({ ok: true, json: async () => payload });
    await new Promise(setImmediate);
  };
  await respond(pending[0], attentionWarning());
  assert.equal(strip.hidden, false);
  const message = document.getElementById("attention-message");
  const details = document.getElementById("attention-details");
  assert.equal(details.hidden, true);
  message.listeners.click();
  assert.equal(details.hidden, false);
  assert.equal(message.attributes["aria-expanded"], "true");

  await dashboard.refresh();
  dashboard.state.target = "beta";
  await dashboard.refresh(false);
  assert.equal(pending[1].signal.aborted, true);
  assert.equal(pending[2].path, "/api/attention?target=beta");
  pending[2].reject(new Error("optional endpoint failed"));
  await respond(pending[1], attentionWarning());
  assert.equal(strip.hidden, true);
  assert.equal(dashboard.state.target, "beta");
  assert.equal(timers.length, 4);

  timers.at(-1).callback();
  await new Promise(setImmediate);
  assert.equal(pending[3].path, "/api/attention?target=beta");
  await respond(pending[3], attentionWarning("beta"));
  assert.equal(strip.hidden, false);
  assert.equal(timers.length, 5);

  // A failed dashboard refresh hides the current warning and blocks a late result.
  await dashboard.refresh();
  const stale = pending.at(-1);
  failDashboard = true;
  await dashboard.refresh(false);
  assert.match(document.getElementById("app-status").innerHTML, /API error/);
  assert.equal(strip.hidden, true);
  assert.equal(stale.signal.aborted, true);
  await respond(stale, attentionWarning("beta"));
  assert.equal(strip.hidden, true);

  failDashboard = false;
  await dashboard.refresh(false);
  assert.notEqual(pending.at(-1), stale);
  await respond(pending.at(-1), attentionWarning("beta"));
  assert.equal(strip.hidden, false);

  document.getElementById("attention-dismiss").listeners.click();
  assert.equal(strip.hidden, true);
  failDashboard = true;
  await dashboard.refresh();
  failDashboard = false;
  await dashboard.refresh();
  await respond(pending.at(-1), attentionWarning("beta"));
  assert.equal(strip.hidden, true);

  // A stale page can keep its strip after a restart disables the endpoint.
  dashboard.state.target = "alpha";
  await dashboard.refresh();
  await respond(pending.at(-1), attentionWarning());
  assert.equal(strip.hidden, false);

  await dashboard.refresh();
  pending.at(-1).resolve({ ok: false, status: 404 });
  await new Promise(setImmediate);
  assert.equal(strip.hidden, true);
  const requestCount = pending.length;
  const timerCount = timers.length;
  timers.at(-1).callback();
  await new Promise(setImmediate);
  assert.equal(timers.length, timerCount + 1);
  assert.equal(pending.length, requestCount + 1);
  assert.equal(pending.at(-1).path, "/api/attention?target=alpha");
  assert.doesNotMatch(document.getElementById("app-status").innerHTML, /API error/);

  document.getElementById("target-select").listeners.change({ target: { value: "gamma" } });
  await new Promise(setImmediate);
  assert.equal(dashboard.state.target, "gamma");
  assert.equal(pending.at(-1).path, "/api/attention?target=gamma");
  await respond(pending.at(-1), attentionWarning("gamma"));
  assert.equal(strip.hidden, false);
});

test("dashboard initializes and recovers without Attention markup", async (t) => {
  const previous = { document: global.document, window: global.window, fetch: global.fetch, Chart: global.Chart };
  const requests = [];
  const timers = [];
  const document = dashboardDocument(false);
  let failDashboard = false;
  Object.assign(global, {
    document,
    window: { location: { search: "?target=alpha", pathname: "/" }, addEventListener() {}, history: { pushState() {}, replaceState() {} } },
    Chart: class {
      constructor(_canvas, config) { this.data = config.data; this.options = config.options; }
      update() {}
    },
    async fetch(path) {
      const url = new URL(path, "http://test");
      requests.push(url.pathname);
      if (failDashboard) return { ok: false, status: 500 };
      const target = url.searchParams.get("target");
      const payload = url.pathname === "/api/summary" ? {
        selected_target: { name: target }, targets: [], latest: { status: "success" },
        latest_point: { requests: 1 }, monitor: { last_successful_poll_at: "2026-11-20T12:10:00Z" }
      } : url.pathname === "/api/series" ? { points: [{ timestamp: "2026-11-20T12:10:00Z", requests: 1 }] } : [];
      return { ok: true, json: async () => payload };
    }
  });
  t.after(() => Object.assign(global, previous));
  t.mock.method(global, "setTimeout", (callback, delay) => timers.push({ callback, delay }));
  t.mock.method(global, "clearTimeout", () => {});

  dashboard.initDashboard();
  await new Promise(setImmediate);
  assert.equal(dashboard.state.target, "alpha");
  assert.equal(timers.at(-1).delay, 30000);

  document.getElementById("target-select").listeners.change({ target: { value: "beta" } });
  await new Promise(setImmediate);
  assert.equal(dashboard.state.target, "beta");

  let now = dashboard.state.historyDue;
  t.mock.method(Date, "now", () => now);
  failDashboard = true;
  timers.at(-1).callback();
  await new Promise(setImmediate);
  assert.match(document.getElementById("app-status").innerHTML, /API error/);

  now += 30000;
  failDashboard = false;
  timers.at(-1).callback();
  await new Promise(setImmediate);
  assert.doesNotMatch(document.getElementById("app-status").innerHTML, /API error/);
  assert.equal(timers.at(-1).delay, 30000);
  assert.deepEqual(requests, Array.from({ length: 4 }, () => ["/api/summary", "/api/events", "/api/series"]).flat());
});

test("all history ranges refresh at their cadence while current data updates every tick", async (t) => {
  const previous = { document: global.document, window: global.window, fetch: global.fetch };
  const document = dashboardDocument();
  let now = 100000;
  let timer;
  let polls = 0;
  let history = 0;
  Object.assign(global, {
    document,
    window: { location: { search: "", pathname: "/" }, addEventListener() {}, history: { pushState() {}, replaceState() {} } },
    async fetch(path) {
      let payload = [];
      if (path.startsWith("/api/summary")) {
        assert.match(path, /current=true/);
        polls++;
        payload = {
          selected_target: { name: "alpha" },
          monitor: { last_successful_poll_at: "2026-11-20T12:10:00Z" },
          latest: { status: "ok", id: 1, result: { samples: [{ key: "process_cpu_usage", value: polls }] } },
          latest_point: { requests: 1, process_cpu_usage: polls },
          current_host_disk: { used_bytes: polls * 1024 ** 3, total_bytes: 100 * 1024 ** 3, usage: polls / 100 }
        };
      } else if (path.startsWith("/api/series")) {
        ++history;
        payload = { points: [{ requests: history }] };
      }
      return { ok: true, json: async () => payload };
    }
  });
  t.after(() => Object.assign(global, previous));
  t.mock.method(Date, "now", () => now);
  t.mock.method(global, "setTimeout", (callback, delay) => {
    assert.equal(delay, 30000);
    timer = callback;
  });
  t.mock.method(global, "clearTimeout", () => {});
  dashboard.state.target = "alpha";
  dashboard.state.charts = chartStubs();

  for (const [range, ticks] of Object.entries({ "1h": 1, "24h": 1, "7d": 2, "30d": 4, "90d": 10 })) {
    dashboard.state.range = range;
    await dashboard.refresh(false);
    const initialHistory = history;
    const initialPolls = polls;
    for (let tick = 1; tick <= ticks; tick++) {
      now += 30000;
      timer();
      await new Promise(setImmediate);
      assert.equal(polls, initialPolls + tick);
      assert.equal(history, initialHistory + Number(tick === ticks));
      assert.ok(document.getElementById("host-disk-note").textContent.includes(polls + ".0 GB /"));
      assert.match(document.getElementById("latest-json").textContent, new RegExp('"value": ' + polls));
    }
  }
  now += 30000;
  document.hidden = true;
  const counts = [polls, history];
  timer();
  await new Promise(setImmediate);
  assert.deepEqual([polls, history], counts);
  document.hidden = false;
  await dashboard.refresh();
  assert.deepEqual([polls, history], counts.map(count => count + 1));
});

test("a slow history request leaves status free to refresh and retries after failure", async (t) => {
  const previous = { document: global.document, window: global.window, fetch: global.fetch };
  const document = dashboardDocument(false);
  let timer;
  let now = 100000;
  let polls = 0;
  const history = [];
  Object.assign(global, {
    document,
    window: { location: { search: "", pathname: "/" }, addEventListener() {}, history: { pushState() {}, replaceState() {} } },
    async fetch(path) {
      if (path.startsWith("/api/series")) {
        return new Promise((resolve, reject) => history.push({ resolve, reject }));
      }
      const payload = path.startsWith("/api/summary") ? {
        selected_target: { name: "alpha" },
        monitor: { last_successful_poll_at: "2026-11-20T12:10:00Z" },
        latest: { poll: ++polls }
      } : [];
      // The first poll has yet to produce a usable chart point.
      if (payload.latest && polls > 1) payload.latest_point = { requests: 1 };
      return { ok: true, json: async () => payload };
    }
  });
  t.after(() => Object.assign(global, previous));
  t.mock.method(Date, "now", () => now);
  t.mock.method(global, "setTimeout", (callback, delay) => { timer = { callback, delay }; });
  t.mock.method(global, "clearTimeout", () => {});
  dashboard.state.charts = chartStubs();
  dashboard.state.target = "alpha";
  dashboard.state.range = "90d";
  const initial = dashboard.refresh();
  await new Promise(setImmediate);
  assert.equal(timer.delay, 1500);
  assert.equal(history.length, 1);
  now += timer.delay;
  timer.callback();
  await new Promise(setImmediate);
  assert.equal(timer.delay, 30000);
  assert.match(document.getElementById("latest-json").textContent, /"poll": 2/);
  assert.equal(history.length, 1);
  history[0].reject(new Error("history unavailable"));
  await initial;
  assert.doesNotMatch(document.getElementById("app-status").innerHTML, /API error/);
  now += timer.delay;
  timer.callback();
  await new Promise(setImmediate);
  assert.equal(history.length, 2);
  resolveResponse(history[1], { points: [{ requests: 2 }] });
  await new Promise(setImmediate);
  assert.deepEqual(dashboard.state.charts.requests.data.datasets[0].data, [2]);
});

test("history and events report failures and only retain data for the current selection", async (t) => {
  const previous = { document: global.document, window: global.window, fetch: global.fetch };
  const document = dashboardDocument(false);
  let failDetails = false;
  Object.assign(global, {
    document,
    window: { location: { search: "", pathname: "/" }, addEventListener() {}, history: { pushState() {}, replaceState() {} } },
    async fetch(path) {
      if (path.startsWith("/api/summary")) {
        return { ok: true, json: async () => ({
          selected_target: { name: "alpha" },
          latest: { status: "ok" },
          latest_point: { requests: 1 },
          monitor: { last_successful_poll_at: "2026-12-11T12:00:00Z" }
        }) };
      }
      if (failDetails) return { ok: false, status: 503 };
      return { ok: true, json: async () => path.startsWith("/api/series") ? { points: [{ requests: 2 }] } : [] };
    }
  });
  t.after(() => Object.assign(global, previous));
  dashboard.state.charts = chartStubs();
  dashboard.state.target = "alpha";
  const data = () => dashboard.state.charts.requests.data.datasets[0].data;
  const events = document.getElementById("events");
  const historyStatus = document.getElementById("history-status");
  const eventsStatus = document.getElementById("events-status");

  await dashboard.refresh();
  assert.deepEqual(data(), [2]);
  assert.match(events.innerHTML, /No recent events/);

  failDetails = true;
  await dashboard.refresh();
  assert.deepEqual(data(), [2]);
  assert.match(events.innerHTML, /No recent events/);
  assert.match(historyStatus.textContent, /Showing the last loaded history/);
  assert.match(eventsStatus.textContent, /Could not refresh recent events/);
  assert.doesNotMatch(document.getElementById("app-status").innerHTML, /API error/);

  dashboard.state.range = "7d";
  const changed = dashboard.refresh();
  assert.deepEqual(data(), []);
  assert.equal(events.innerHTML, "");
  assert.match(historyStatus.textContent, /Loading/);
  assert.match(eventsStatus.textContent, /Loading/);
  await changed;
  assert.equal(historyStatus.textContent, "Could not load chart history.");
  assert.match(eventsStatus.textContent, /Could not refresh recent events/);

  failDetails = false;
  await dashboard.refresh();
  assert.deepEqual(data(), [2]);
  assert.match(events.innerHTML, /No recent events/);
  assert.equal(historyStatus.textContent, "");
  assert.equal(eventsStatus.textContent, "");
});

test("switching targets clears the previous summary even if the next summary fails", async (t) => {
  const previous = { document: global.document, window: global.window, fetch: global.fetch };
  const document = dashboardDocument(false);
  const element = id => document.getElementById(id);
  Object.assign(global, {
    document,
    window: { location: { search: "", pathname: "/" }, addEventListener() {}, history: { pushState() {}, replaceState() {} } },
    async fetch(path) {
      if (path.includes("target=beta")) return { ok: false, status: 503 };
      if (!path.startsWith("/api/summary")) return { ok: true, json: async () => [] };
      return { ok: true, json: async () => ({
        selected_target: { name: "alpha", endpoint: "alpha.example", type: "spring" },
        latest: { result: { db_health_status: "UP", process_start_time: "2026-12-01T10:00:00Z" } },
        latest_restart_status: "found", latest_restart: "2026-12-01T10:00:00Z",
        monitor: { consecutive_poll_failures: 3, last_poll_error_summary: "alpha failed" }
      }) };
    }
  });
  t.after(() => Object.assign(global, previous));
  dashboard.state.charts = chartStubs();
  dashboard.state.target = "alpha";
  await dashboard.refresh();
  assert.match(element("db-health").innerHTML, /UP/);
  assert.equal(element("poll-error").textContent, "alpha failed");
  dashboard.state.target = "beta";
  const pending = dashboard.refresh();
  assert.equal(element("latest-json").textContent, "");
  assert.equal(element("target-select").value, "beta");
  await pending;
  assert.match(element("app-status").innerHTML, /API error/);
  assert.doesNotMatch(element("db-health").innerHTML, /UP/);
  assert.equal(element("target-endpoint").title, "Endpoint unavailable");
  assert.equal(element("poll-error").title, "");
  assert.equal(element("poll-last-success").hidden, true);
  for (const id of ["process-start", "restart-detected", "failures", "poll-status-state"]) {
    assert.equal(element(id).textContent, "Unavailable");
  }
});

function chartStubs() {
  const chart = (datasets) => ({ data: { labels: [], datasets: Array.from({ length: datasets }, () => ({ data: [] })) }, options: { scales: { y1: { title: {} } } }, update() {} });
  return { requests: chart(1), errors: chart(3), latency: chart(1), runtime: chart(2), hostRuntime: chart(3), hostDisk: chart(2) };
}

function rangeButton(range) {
  const button = {
    active: false,
    attributes: {},
    dataset: { range },
    classList: { toggle(_name, active) { button.active = active; } },
    setAttribute(name, value) { this.attributes[name] = value; }
  };
  return button;
}

function dashboardDocument(attentionEnabled = true) {
  const elements = new Map();
  const element = (tag = "div") => ({
    tagName: tag.toUpperCase(),
    attributes: {},
    listeners: {},
    addEventListener(name, listener) { this.listeners[name] = listener; },
    children: [],
    hidden: false,
    textContent: "",
    innerHTML: "",
    className: "",
    title: "",
    classList: {
      toggles: {},
      toggle(name, active) { this.toggles[name] = active; }
    },
    setAttribute(name, value) { this.attributes[name] = value; },
    removeAttribute(name) { delete this.attributes[name]; },
    dataset: {},
    appendChild(child) { this.children.push(child); },
    querySelectorAll() { return []; }
  });
  const select = element();
  select.dataset.targets = JSON.stringify(["alpha", "beta", "gamma"]);
  elements.set("target-select", select);
  return {
    addEventListener() {},
    querySelectorAll() { return []; },
    getElementById(id) {
      if (!attentionEnabled && id.startsWith("attention-")) return null;
      if (!elements.has(id)) elements.set(id, element());
      return elements.get(id);
    },
    createElement: element
  };
}

function targetSummary(healthStatus, pollStatus, consecutiveFailures = 0) {
  return {
    latest: { status: pollStatus, result: { health_status: healthStatus } },
    status: { consecutive_poll_failures: consecutiveFailures }
  };
}

function resolveResponse(request, payload) {
  request.resolve({ ok: true, json: async () => payload });
}

function resolveCurrent(requests, target) {
  resolveResponse(requests[0], { selected_target: { name: target }, targets: [], monitor: {}, latest: {} });
  resolveResponse(requests[1], []);
}

function resetDashboardState() {
  if (dashboard.state.refreshTimer !== null) clearTimeout(dashboard.state.refreshTimer);
  dashboard.state.range = "1h";
  dashboard.state.target = "";
  dashboard.state.charts = {};
  dashboard.state.currentRequest = null;
  dashboard.state.historyRequest = null;
  dashboard.state.historyDue = 0;
  dashboard.state.selectionQuery = "";
  dashboard.state.refreshTimer = null;
  dashboard.state.startupRefreshStartedAtByTarget = Object.create(null);
  dashboard.state.renderedSeriesQuery = "";
  dashboard.state.attentionEnabled = false;
  dashboard.state.attentionTarget = null;
  dashboard.state.attentionRequest = null;
  dashboard.state.attentionDashboardFailed = false;
  dashboard.state.attentionCheck = null;
  dashboard.state.dismissedAttention.clear();
}


test("CPU chart uses one unit, shows uncertainty, and resets on target changes", () => {
  const originalDocument = global.document;
  const originalChart = global.Chart;
  global.document = dashboardDocument();
  global.Chart = class {
    constructor(_canvas, config) { this.data = config.data; this.options = config.options; }
    update() {}
  };
  try {
    dashboard.buildCharts();
    dashboard.renderSeries({ cpu_unit: "cores", cpu_unit_assumed: true,
      cpu_unit_conflict: true, points: [{ process_cpu_usage: 2.75 }, { process_cpu_usage: null }] });
    const chart = dashboard.state.charts.runtime;
    assert.deepEqual(chart.data.datasets[1].data, [2.75, null]);
    assert.equal(chart.data.datasets[1].unit, "cores");
    assert.equal(chart.options.scales.y1.title.text, "cores");
    const cpuTooltip = () => chart.options.plugins.tooltip.callbacks.label({
      dataset: chart.data.datasets[1], parsed: { y: chart.data.datasets[1].data[0] }
    });
    assert.equal(cpuTooltip(), "Process CPU: 2.75 cores");
    assert.match(document.getElementById("runtime-note").textContent, /without units use the current target integration's unit/);
    assert.match(document.getElementById("runtime-note").textContent, /may be inaccurate if the integration changed/);
    assert.match(document.getElementById("runtime-note").textContent, /conflicting units omitted/);
    dashboard.renderSeries({ cpu_unit: "ratio", points: [{ process_cpu_usage: 0.25 }] });
    assert.deepEqual(chart.data.datasets[1].data, [25]);
    assert.equal(chart.data.datasets[1].unit, "percent");
    assert.equal(chart.options.scales.y1.title.text, "%");
    assert.equal(cpuTooltip(), "Process CPU: 25.0%");
    assert.equal(document.getElementById("runtime-note").textContent, "");
    dashboard.renderSeries({ cpu_unit: "cores", cpu_unit_conflict: true, points: [{ process_cpu_usage: null }] });
    assert.equal(document.getElementById("metrics-section").hidden, false);
    assert.equal(document.getElementById("process-section").hidden, false);
    assert.match(document.getElementById("runtime-note").textContent, /conflicting units omitted/);
    dashboard.renderSeries({ cpu_unit: "cores", points: [{ process_cpu_usage: 2.75 }] });
    assert.deepEqual(chart.data.datasets[1].data, [2.75]);
    assert.equal(chart.data.datasets[1].unit, "cores");
    assert.equal(chart.options.scales.y1.title.text, "cores");
    assert.equal(cpuTooltip(), "Process CPU: 2.75 cores");
    assert.equal(document.getElementById("runtime-note").textContent, "");
  } finally {
    global.document = originalDocument;
    global.Chart = originalChart;
  }
});


test("Caddy explains collection status and keeps 502 traffic UP without app lifecycle or resource data", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;
  dashboard.state.charts = chartStubs();
  const metadata = { name: "edge", type: "caddy", endpoint: "http://caddy:9180/metrics" };
  const latest = { status: "ok", result: { samples: [
    { key: "http_5xx_total", kind: "counter", value: 1 }
  ] } };
  const explanation = "UP means StatLite can collect Caddy metrics. It does not guarantee that the upstream application is healthy.";
  try {
    dashboard.renderSummary({ selected_target: metadata, targets: [{ metadata, latest }], latest, latest_restart_status: "none" });
    assert.match(dashboard.targetTypeHelp("caddy"), /one exact host.*measured at Caddy.*health and resources are unavailable/);
    assert.match(document.getElementById("app-status").innerHTML, />UP</);
    assert.equal(document.getElementById("app-status-tooltip").textContent, explanation);
    for (const id of ["app-status", "target-status"]) {
      assert.ok(document.getElementById(id).attributes["aria-label"].includes(explanation));
    }
    assert.equal(document.getElementById("process-start").textContent, "Unknown");
    assert.equal(document.getElementById("restart-detected").textContent, "Unavailable");
    assert.match(document.getElementById("db-health").innerHTML, /Not reported/);
    dashboard.renderSeries({ points: [{ requests: 5, http_404: 1, http_4xx: 2, http_5xx: 2, average_latency_seconds: 0.1 }] });
    assert.equal(document.getElementById("application-section").hidden, false);
    assert.equal(document.getElementById("process-section").hidden, true);
    assert.equal(document.getElementById("host-section").hidden, true);
    assert.deepEqual(dashboard.state.charts.requests.data.datasets[0].data, [5]);
    assert.deepEqual(dashboard.state.charts.latency.data.datasets[0].data, [100]);
    for (const status of ["error", ""]) {
      const presentation = dashboard.targetPresentation({ metadata, latest: { status } });
      dashboard.renderApplicationStatus(presentation);
      assert.equal(presentation.label, status ? "DOWN" : "Not reporting");
      assert.equal(document.getElementById("app-status-tooltip").textContent, explanation);
    }
  } finally {
    global.document = originalDocument;
  }
});


test("Caddy and Traefik preserve primary help and recommend a direct integration", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;
  try {
    dashboard.renderTargetContext([], { type: "caddy" });
    assert.equal(document.getElementById("target-type-help").textContent,
      "Monitors HTTP requests for one exact host through Caddy. Response time is measured at Caddy; application health and resources are unavailable.");
    assert.equal(document.getElementById("target-type-note").textContent,
      "For deeper application metrics, you can configure a direct StatLite integration.");
    assert.equal(document.getElementById("target-type-note").hidden, false);

    dashboard.renderTargetContext([], { type: "traefik" });
    assert.equal(document.getElementById("target-type-help").textContent, dashboard.targetTypeHelp("traefik"));
    assert.equal(document.getElementById("target-type-note").textContent,
      "For deeper application metrics, you can configure a direct StatLite integration.");
    assert.equal(document.getElementById("target-type-note").hidden, false);

    dashboard.renderTargetContext([], { type: "spring" });
    assert.equal(document.getElementById("target-type-help").textContent, dashboard.targetTypeHelp("spring"));
    assert.equal(document.getElementById("target-type-note").hidden, true);
    assert.equal(document.getElementById("target-type-note").textContent, "");
  } finally {
    global.document = originalDocument;
  }
});

test("Traefik reports service collection status and leaves backend restart unavailable", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;
  const metadata = { name: "edge", type: "traefik", endpoint: "http://traefik:8082/metrics" };
  const latest = { status: "ok", result: { samples: [] } };
  try {
    dashboard.renderSummary({ selected_target: metadata, targets: [{ metadata, latest }], latest, latest_restart_status: "none" });
    assert.match(document.getElementById("app-status").innerHTML, />UP</);
    assert.match(document.getElementById("app-status").attributes["aria-label"], /Collection status: UP.*Backend health is unavailable/);
    assert.equal(document.getElementById("restart-detected").textContent, "Unavailable");
  } finally {
    global.document = originalDocument;
  }
});

test("selected integration help updates across recipes, native targets, and generic fallbacks", () => {
  const originalDocument = global.document;
  const document = dashboardDocument();
  global.document = document;
  const recipe = { name: "app", type: "statlite-metrics" };
  const native = { name: "native", type: "express" };
  const targets = [{ metadata: recipe }, { metadata: native }];

  try {
    const link = document.getElementById("target-type-link");
    const suffix = document.getElementById("target-type-suffix");
    const help = document.getElementById("target-type-help");
    const runtime = document.getElementById("runtime-tooltip");
    const assertGuide = (name, path, expectedSuffix = "") => {
      assert.equal(link.textContent, name);
      assert.equal(link.attributes.href, "https://github.com/PVRLabs/statlite/blob/main/docs/" + path);
      assert.equal(suffix.textContent, expectedSuffix);
    };

    for (const [id, name, path, measurement] of [
      ["axum", "Axum", "rust/axum.md", "CPU usage in cores. Memory is resident set size (RSS) on Linux."],
      ["actix-web", "Actix Web", "rust/actix-web.md", "CPU usage in cores. Memory is resident set size (RSS) on Linux."],
      ["express", "Express", "node/express.md", "CPU usage in cores. Memory is V8 heap used."],
      ["bottle", "Bottle", "python/bottle.md", "CPU usage in cores. Memory is current traced Python allocations."],
      ["nextjs", "Next.js", "node/nextjs.md", "CPU usage in cores. Memory is V8 heap used."],
      ["sveltekit", "SvelteKit", "node/sveltekit.md", "CPU usage in cores. Memory is V8 heap used."],
      ["gin", "Gin", "go/gin.md", "Estimated CPU usage in cores. Memory is currently allocated Go heap."]
    ]) {
      dashboard.renderSummary({ targets, selected_target: recipe, metrics_v1_integration: id });
      assertGuide(name, "integrate/" + path, " · Metrics v1");
      assert.equal(help.textContent, "Collects metrics from " + name + " through a StatLite Metrics v1 endpoint.");
      assert.equal(runtime.textContent, measurement);
    }

    dashboard.renderSummary({ targets, selected_target: recipe });
    const genericHelp = help.textContent;
    dashboard.renderSummary({ targets, selected_target: recipe, metrics_v1_integration: "nextjs" });
    for (const [id, expected] of [
      ["my-framework", "My-framework"],
      ["myApp", "MyApp"],
      ["My  Framework-v1.2", "My  Framework-v1.2"],
      ["2nd_app", "2nd_app"],
      ["__proto__", "__proto__"]
    ]) {
      dashboard.renderSummary({ targets, selected_target: recipe, metrics_v1_integration: id });
      assert.equal(link.textContent, expected);
      assert.equal(link.attributes.href, undefined);
      assert.equal(suffix.textContent, " · Metrics v1");
      assert.equal(help.textContent, genericHelp);
      assert.equal(runtime.textContent, dashboard.runtimeHelp());
    }

    dashboard.renderSummary({ targets, selected_target: native, metrics_v1_integration: "axum" });
    assertGuide("Express", "targets/express.md");
    assert.match(help.textContent, /Prometheus exporter/);
    assert.equal(runtime.textContent, "CPU usage in cores. Memory is V8 heap used.");

    dashboard.renderSummary({ targets, selected_target: recipe });
    assertGuide("StatLite Metrics v1", "integrate/README.md");
    assert.equal(help.textContent, genericHelp);
    assert.equal(runtime.textContent, dashboard.runtimeHelp());

    const laravel = { name: "laravel-demo", type: "laravel" };
    dashboard.renderSummary({ targets: [{ metadata: laravel }], selected_target: laravel });
    assertGuide("Laravel", "targets/laravel.md");
    assert.match(help.textContent, /Laravel request counts.*Saimaz Prometheus exporter/);
    assert.equal(runtime.textContent, "Process CPU and memory are unavailable.");

    const custom = { name: "demo", type: "unmapped-target" };
    dashboard.renderSummary({ targets: [{ metadata: custom }], selected_target: custom });
    assert.equal(link.textContent, "Unmapped-target");
    assert.equal(link.attributes.href, undefined);

    dashboard.renderSummary({ targets, selected_target: {} });
    assert.equal(link.attributes.href, undefined);
  } finally {
    global.document = originalDocument;
  }
});
