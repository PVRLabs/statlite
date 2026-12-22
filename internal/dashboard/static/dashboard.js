// This file owns the dependency-free StatLite dashboard behavior.

const state = {
  range: "1h",
  target: "",
  charts: {},
  currentRequest: null,
  historyRequest: null,
  historyDue: 0,
  selectionQuery: "",
  refreshTimer: null,
  startupRefreshStartedAtByTarget: Object.create(null),
  attentionEnabled: false,
  attentionTarget: null,
  attentionRequest: null,
  attentionDashboardFailed: false,
  attentionCheck: null,
  dismissedAttention: new Map(),
  renderedSeriesQuery: ""
};

const NORMAL_REFRESH_INTERVAL = 30000;
const HISTORY_INTERVALS = { "1h": 30000, "24h": 30000, "7d": 60000, "30d": 120000, "90d": 300000 };
const STARTUP_REFRESH_INTERVAL = 1500;
const STARTUP_REFRESH_WINDOW = 10000;

const palette = {
  requests: "#60a5fa",
  latency: "#2fd36b",
  heap: "#60a5fa",
  cpu: "#2fd36b",
  http404: "#f59e0b",
  http4xx: "#a78bfa",
  http5xx: "#ef4444",
  grid: "rgba(148, 163, 184, 0.14)",
  ticks: "#8b949e",
  text: "#e5e7eb"
};

const lineStyle = {
  borderWidth: 2,
  pointRadius: 0,
  pointHoverRadius: 5,
  pointHitRadius: 8
};

function attachInteractions() {
  document.querySelectorAll("[data-range]").forEach((button) => {
    button.addEventListener("click", () => {
      state.range = button.dataset.range;
      renderRangeSelection();
      updateURL();
      refresh(false);
    });
  });

  document.getElementById("target-select").addEventListener("change", (event) => {
    state.target = event.target.value;
    updateURL();
    refresh();
  });

  if (state.attentionEnabled) {
    document.getElementById("attention-message").addEventListener("click", () => {
      const details = document.getElementById("attention-details");
      details.hidden = !details.hidden;
      document.getElementById("attention-message").setAttribute("aria-expanded", String(!details.hidden));
    });
    document.getElementById("attention-dismiss").addEventListener("click", dismissAttention);
  }

  document.querySelectorAll(".help").forEach((button) => {
    button.addEventListener("click", (event) => {
      event.stopPropagation();
      const open = button.classList.toggle("open");
      button.setAttribute("aria-expanded", String(open));
      document.querySelectorAll(".help.open").forEach((item) => {
        if (item !== button) closeHelp(item);
      });
    });
  });

  document.addEventListener("click", () => {
    document.querySelectorAll(".help.open").forEach(closeHelp);
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      document.querySelectorAll(".help.open").forEach(closeHelp);
    }
  });
}

function renderRangeSelection() {
  document.querySelectorAll("[data-range]").forEach((button) => {
    const active = button.dataset.range === state.range;
    button.classList.toggle("active", active);
    button.setAttribute("aria-pressed", String(active));
  });
}

function closeHelp(button) {
  button.classList.remove("open");
  button.setAttribute("aria-expanded", "false");
}

function buildCharts() {
  state.charts.requests = new Chart(document.getElementById("requests-chart"), {
    type: "line",
    data: { labels: [], datasets: [{ label: "Requests", unit: "requests", data: [], borderColor: palette.requests, backgroundColor: "rgba(96, 165, 250, 0.12)", ...lineStyle, tension: 0.25, spanGaps: false }] },
    options: chartOptions("requests_extended")
  });
  state.charts.errors = new Chart(document.getElementById("errors-chart"), {
    type: "line",
    data: { labels: [], datasets: [
      { label: "404", unit: "responses", data: [], borderColor: palette.http404, ...lineStyle, tension: 0.25, spanGaps: false },
      { label: "4xx", unit: "responses", data: [], borderColor: palette.http4xx, ...lineStyle, tension: 0.25, spanGaps: false },
      { label: "5xx", unit: "responses", data: [], borderColor: palette.http5xx, ...lineStyle, tension: 0.25, spanGaps: false }
    ] },
    options: chartOptions("errors_extended")
  });
  state.charts.latency = new Chart(document.getElementById("latency-chart"), {
    type: "line",
    data: { labels: [], datasets: [{ label: "Latency", unit: "ms", data: [], borderColor: palette.latency, backgroundColor: "rgba(47, 211, 107, 0.12)", ...lineStyle, tension: 0.25, spanGaps: false }] },
    options: latencyOptions()
  });
  state.charts.runtime = new Chart(document.getElementById("runtime-chart"), {
    type: "line",
    data: { labels: [], datasets: [
      { label: "Runtime memory", unit: "mb", data: [], borderColor: palette.heap, ...lineStyle, yAxisID: "y", tension: 0.25, spanGaps: false },
      { label: "Process CPU", unit: "percent", data: [], borderColor: palette.cpu, ...lineStyle, yAxisID: "y1", tension: 0.25, spanGaps: false }
    ] },
    options: runtimeOptions()
  });
  state.charts.hostRuntime = new Chart(document.getElementById("host-runtime-chart"), {
    type: "line",
    data: { labels: [], datasets: [
      { label: "RAM used", unit: "gb", data: [], borderColor: palette.heap, ...lineStyle, yAxisID: "y", tension: 0.25, spanGaps: false },
      { label: "RAM total", unit: "gb", data: [], borderColor: palette.ticks, ...lineStyle, borderWidth: 1, borderDash: [5, 4], pointRadius: 0, pointHoverRadius: 4, yAxisID: "y", tension: 0.25, spanGaps: false },
      { label: "Host CPU", unit: "percent", data: [], borderColor: palette.cpu, ...lineStyle, yAxisID: "y1", tension: 0.25, spanGaps: false }
    ] },
    options: resourceOptions()
  });
  state.charts.hostDisk = diskChart("host-disk-chart");
}

function diskChart(id) {
  return new Chart(document.getElementById(id), {
    type: "line",
    data: { labels: [], datasets: [
      { label: "Disk used", unit: "gb", data: [], borderColor: palette.heap, ...lineStyle, yAxisID: "y", tension: 0.25, spanGaps: false },
      { label: "Disk total", unit: "gb", data: [], borderColor: palette.ticks, ...lineStyle, borderWidth: 1, borderDash: [5, 4], pointRadius: 0, pointHoverRadius: 4, yAxisID: "y", tension: 0.25, spanGaps: false }
    ] },
    options: diskOptions()
  });
}

function chartOptions(extendedField) {
  return {
    responsive: true,
    maintainAspectRatio: false,
    animation: false,
    interaction: { mode: "index", intersect: false },
    plugins: {
      legend: { display: true, labels: { boxWidth: 32, boxHeight: 8, usePointStyle: true, pointStyle: "line", color: palette.text } },
      tooltip: { callbacks: {
        ...(extendedField ? {
          title: ([item] = []) => intervalTitle(item?.chart?.$series, item?.dataIndex, extendedField),
          afterBody: ([item] = []) => tooltipInterval(item?.chart?.$series, item?.dataIndex, extendedField).extended
            ? ["Values may include activity", "from before the displayed interval."] : []
        } : {}),
        label: (ctx) => ctx.dataset.label + ": " + formatValue(ctx.parsed.y, ctx.dataset.unit)
      } }
    },
    scales: {
      x: { ticks: { color: palette.ticks, maxRotation: 0, autoSkip: true, maxTicksLimit: 8 }, grid: { display: false } },
      y: { beginAtZero: true, ticks: { color: palette.ticks, precision: 0 }, grid: { color: palette.grid } }
    }
  };
}

function latencyOptions() {
  const options = chartOptions("latency_extended");
  options.scales = {
    x: { ticks: { color: palette.ticks, maxRotation: 0, autoSkip: true, maxTicksLimit: 8 }, grid: { display: false } },
    y: { beginAtZero: true, title: { display: true, text: "ms", color: palette.ticks }, ticks: { color: palette.ticks }, grid: { color: palette.grid } }
  };
  return options;
}

function runtimeOptions() {
  const options = chartOptions();
  options.scales = {
    x: { ticks: { color: palette.ticks, maxRotation: 0, autoSkip: true, maxTicksLimit: 8 }, grid: { display: false } },
    y: { beginAtZero: true, position: "left", title: { display: true, text: "MB", color: palette.ticks }, ticks: { color: palette.ticks }, grid: { color: palette.grid } },
    y1: { beginAtZero: true, position: "right", title: { display: true, text: "%", color: palette.ticks }, ticks: { color: palette.ticks }, grid: { drawOnChartArea: false } }
  };
  return options;
}

function resourceOptions() {
  const options = chartOptions();
  options.scales = {
    x: { ticks: { color: palette.ticks, maxRotation: 0, autoSkip: true, maxTicksLimit: 8 }, grid: { display: false } },
    y: { beginAtZero: true, position: "left", title: { display: true, text: "GB", color: palette.ticks }, ticks: { color: palette.ticks }, grid: { color: palette.grid } },
    y1: { beginAtZero: true, max: 100, position: "right", title: { display: true, text: "%", color: palette.ticks }, ticks: { color: palette.ticks }, grid: { drawOnChartArea: false } }
  };
  return options;
}

function diskOptions() {
  const options = chartOptions();
  options.scales = {
    x: { ticks: { color: palette.ticks, maxRotation: 0, autoSkip: true, maxTicksLimit: 8 }, grid: { display: false } },
    y: { beginAtZero: true, position: "left", title: { display: true, text: "GB", color: palette.ticks }, ticks: { color: palette.ticks }, grid: { color: palette.grid } }
  };
  return options;
}

async function refresh(includeAttention = true, forceHistory = true) {
  if (document.hidden) return;
  const query = selectedQuery();
  if (state.currentRequest?.query === query) return;
  state.currentRequest?.controller?.abort();
  if (state.historyRequest && state.historyRequest.query !== query) {
    state.historyRequest.controller?.abort();
    state.historyRequest = null;
  }
  if (state.selectionQuery !== query) {
    if (state.selectionQuery && new URLSearchParams(state.selectionQuery).get("target") !== state.target) {
      clearTargetSummary();
    }
    state.selectionQuery = query;
    state.historyDue = 0;
    state.renderedSeriesQuery = "";
    renderSeries({ points: [] });
    document.getElementById("host-disk-note").textContent = "";
    document.getElementById("events").innerHTML = "";
    setText("history-status", "Loading chart history…");
    setText("events-status", "Loading recent events…");
  }
  if (state.attentionEnabled && state.attentionTarget !== state.target) {
    cancelAttentionRequest();
    hideAttention();
  }
  clearTimeout(state.refreshTimer);
  state.refreshTimer = null;
  const request = { query, controller: createRequestController() };
  state.currentRequest = request;
  const startedAt = Date.now();
  const signal = request.controller?.signal;
  const isCurrent = () => state.currentRequest === request && selectedQuery() === query;

  // Render current status as soon as it is available. Let these short reads
  // finish before starting history so they get first use of SQLite.
  const [summaryResult] = await Promise.allSettled([
    fetchJSON("/api/summary" + query + "&current=true", signal).then((summary) => {
      if (!isCurrent()) return;
      renderSummary(summary);
      setCurrentResourceNote("host-disk-note", summary.current_host_disk, "Disk");
      document.getElementById("latest-json").textContent = JSON.stringify(summary.latest || {}, null, 2);
      return summary;
    }),
    fetchJSON("/api/events" + query + "&limit=20", signal).then((events) => {
      if (!isCurrent()) return;
      renderEvents(events);
      document.getElementById("events-status").textContent = "";
    }).catch(() => {
      if (isCurrent()) setText("events-status", "Could not refresh recent events.");
    })
  ]);
  if (!isCurrent()) return;
  state.currentRequest = null;
  const summary = summaryResult.value;
  if (summaryResult.status === "rejected") {
    if (state.attentionEnabled) {
      state.attentionDashboardFailed = true;
      cancelAttentionRequest();
      hideAttention();
    }
    renderError(summaryResult.reason);
  } else {
    state.target = summary.selected_target?.name || state.target;
    state.selectionQuery = selectedQuery();
    updateURL();
    if (state.attentionEnabled && (includeAttention || state.attentionTarget !== state.target || state.attentionDashboardFailed)) {
      state.attentionDashboardFailed = false;
      state.attentionTarget = state.target;
      void refreshAttention(state.target);
    }
  }
  const latestPoint = summary?.latest_point;
  const delay = nextRefreshDelay(summary, latestPoint ? { points: [latestPoint] } : null);
  scheduleNextRefresh(delay);
  if (!document.hidden && (forceHistory || startedAt >= state.historyDue)) {
    await refreshHistory(startedAt);
  }
}

function createRequestController() {
  return typeof AbortController === "undefined" ? null : new AbortController();
}

async function refreshHistory(startedAt) {
  const query = selectedQuery();
  if (state.historyRequest?.query === query) return;
  const request = { query, controller: createRequestController() };
  state.historyRequest = request;
  state.historyDue = startedAt + HISTORY_INTERVALS[state.range];
  const isCurrent = () => state.historyRequest === request && selectedQuery() === query;
  try {
    const series = await fetchJSON("/api/series" + query, request.controller?.signal);
    if (!isCurrent()) return;
    if (shouldRenderSeries(query, series)) {
      renderSeries(series);
      if ((series.points || []).length) state.renderedSeriesQuery = query;
      document.getElementById("history-status").textContent = "";
    } else {
      setText("history-status", "No new chart data. Showing the last loaded history.");
    }
  } catch {
    if (isCurrent()) {
      state.historyDue = 0;
      setText("history-status", state.renderedSeriesQuery === query
        ? "Could not refresh chart history. Showing the last loaded history."
        : "Could not load chart history.");
    }
  } finally {
    if (state.historyRequest === request) state.historyRequest = null;
  }
}

function cancelAttentionRequest() {
  const request = state.attentionRequest;
  state.attentionRequest = null;
  request?.controller?.abort();
}

async function refreshAttention(target) {
  if (state.attentionRequest) return;
  const controller = createRequestController();
  const request = { controller };
  state.attentionRequest = request;
  const canRender = () => state.attentionRequest === request &&
    target === state.target && !state.attentionDashboardFailed;
  try {
    const query = new URLSearchParams({ target });
    const result = await fetchJSON("/api/attention?" + query, controller?.signal);
    if (canRender()) renderAttention(target, result);
  } catch {
    if (canRender()) hideAttention();
  } finally {
    if (state.attentionRequest === request) state.attentionRequest = null;
  }
}

function hideAttention() {
  state.attentionCheck = null;
  document.getElementById("attention-strip").hidden = true;
  document.getElementById("attention-details").hidden = true;
  document.getElementById("attention-message").setAttribute("aria-expanded", "false");
}

function dismissAttention() {
  if (!state.attentionCheck) return;
  const dismissed = state.dismissedAttention.get(state.attentionTarget) || new Set();
  dismissed.add(state.attentionCheck);
  state.dismissedAttention.set(state.attentionTarget, dismissed);
  hideAttention();
}

function renderAttention(target, result) {
  if (!result || !Array.isArray(result.conditions) ||
      (result.target != null && result.target !== target) ||
      (result.target == null && (result.conditions.length || result.cleared_checks != null)) ||
      (result.cleared_checks != null && !Array.isArray(result.cleared_checks))) {
    hideAttention();
    return;
  }
  const dismissed = state.dismissedAttention.get(target);
  for (const check of result.cleared_checks || []) dismissed?.delete(check);
  const condition = result.conditions.find((item) => item?.check === "http_5xx_rate");
  if (!condition || dismissed?.has(condition.check)) {
    hideAttention();
    return;
  }

  const start = new Date(condition.start);
  const end = new Date(condition.end);
  const minutes = (end - start) / 60000;
  if (![condition.rate, condition.requests, condition.errors, condition.threshold,
    condition.covered_seconds, minutes].every(Number.isFinite) || minutes <= 0) {
    hideAttention();
    return;
  }

  if (state.attentionCheck !== condition.check) hideAttention();
  state.attentionCheck = condition.check;
  const number = new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 });
  const percent = new Intl.NumberFormat(undefined, { style: "percent", maximumFractionDigits: 2 });
  const rate = `${percent.format(condition.rate)} 5xx`;
  const counts = ` (${number.format(condition.errors)} of ${number.format(condition.requests)} requests) over ${number.format(minutes)} min`;
  setText("attention-rate", rate);
  setText("attention-counts", counts);
  const coverage = `${number.format(condition.covered_seconds / 60)}/${number.format(minutes)} min`;
  setText("attention-details", `Threshold: ${percent.format(condition.threshold)} · Coverage: ${coverage} · Window ending: ${formatDateTime(condition.end)}`);
  document.getElementById("attention-strip").hidden = false;
}

function nextRefreshDelay(summary, series, now = Date.now()) {
  const target = (summary && summary.selected_target && summary.selected_target.name) || state.target || "";
  let startedAt = state.startupRefreshStartedAtByTarget[target];
  if (startedAt == null) {
    startedAt = now;
    state.startupRefreshStartedAtByTarget[target] = startedAt;
  }
  const successfulPoll = summary && summary.monitor && summary.monitor.last_successful_poll_at;
  if (!successfulPoll || !hasUsableSeries(summary, series)) {
    const remaining = STARTUP_REFRESH_WINDOW - (now - startedAt);
    if (remaining > 0) return Math.min(STARTUP_REFRESH_INTERVAL, remaining);
  }
  return NORMAL_REFRESH_INTERVAL;
}

function hasUsableSeries(summary, series) {
  const points = (series && series.points) || [];
  const latest = (summary && summary.latest) || {};
  const samples = ((latest.result || {}).samples) || [];
  const expectsCounterSeries = samples.some((sample) => sample.kind === "counter" && [
    "http_requests_total",
    "http_404_total",
    "http_4xx_total",
    "http_5xx_total"
  ].includes(sample.key));
  if (expectsCounterSeries) {
    const latestAppRunID = latest.app_run_id == null ? null : latest.app_run_id;
    const readinessPoints = series && series.latest_point ? [series.latest_point] : points;
    const currentRunPoints = readinessPoints.filter((point) => {
      const pointAppRunID = point.app_run_id == null ? null : point.app_run_id;
      return pointAppRunID === latestAppRunID;
    });
    return detectCapabilities(currentRunPoints).application;
  }
  const capabilities = detectCapabilities(points);
  return capabilities.application || capabilities.process || capabilities.host;
}

function scheduleNextRefresh(delay) {
  state.refreshTimer = setTimeout(() => {
    state.refreshTimer = null;
    refreshWhenVisible(delay === NORMAL_REFRESH_INTERVAL, delay < NORMAL_REFRESH_INTERVAL);
  }, delay);
}

function selectedQuery() {
  const params = new URLSearchParams();
  if (state.target) params.set("target", state.target);
  params.set("range", state.range);
  return "?" + params.toString();
}

function updateURL() {
  const params = new URLSearchParams(window.location.search);
  if (state.target) params.set("target", state.target);
  params.set("range", state.range);
  const next = window.location.pathname + "?" + params.toString();
  if (next !== window.location.pathname + window.location.search) {
    window.history.replaceState(null, "", next);
  }
}

async function fetchJSON(path, signal) {
  const response = await fetch(path, { headers: { "Accept": "application/json" }, signal });
  if (!response.ok) {
    throw new Error(path + " returned " + response.status);
  }
  return response.json();
}

function clearTargetSummary() {
  const type = document.getElementById("target-select").selectedOptions?.[0]?.dataset.type;
  renderSelectedTarget({ name: state.target, type }, {});
  renderApplicationStatus(targetPresentation({}));
  renderDatabaseHealth();
  renderPollStatus({});
  setText("poll-status-state", "Unavailable");
  setText("process-start", "Unavailable");
  setText("restart-detected", "Unavailable");
  setText("failures", "Unavailable");
  document.getElementById("latest-json").textContent = "";
}

function renderSummary(summary) {
  const latest = summary.latest || {};
  const result = latest.result || {};
  const monitor = summary.monitor || {};
  const selected = summary.selected_target || {};
  const targets = summary.targets || [];
  renderTargetContext(targets, selected, summary.metrics_v1_integration);
  renderFooterSummary(targets);
  renderApplicationStatus(targetPresentation({ latest, status: monitor, metadata: selected }));
  renderDatabaseHealth(result.db_health_status);
  setText("process-start", formatDateTime(result.process_start_time));
  renderRestart(summary);
  setText("failures", String(monitor.consecutive_poll_failures || 0));
  renderPollStatus(monitor);
}

function renderFooterSummary(targets, now = new Date()) {
  const reporting = targets.filter((target) => targetPresentation(target).reporting).length;
  setText("footer-targets", String(targets.length));
  setText("footer-reporting", String(reporting));
  const pollingInterval = document.getElementById("dashboard")?.dataset?.pollingInterval;
  const intervalItem = document.getElementById("footer-poll-interval");
  intervalItem.textContent = pollingInterval ? "Poll interval: " + pollingInterval : "";
  intervalItem.hidden = !pollingInterval;
  document.getElementById("footer-poll-interval-separator").hidden = !pollingInterval;
  setText("footer-refresh", now.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" }));
}

const collectionExplanations = new Map([
  ["caddy", "UP means StatLite can collect Caddy metrics. It does not guarantee that the upstream application is healthy."],
  ["traefik", "UP means StatLite can collect metrics for the selected Traefik service. Backend health is unavailable."],
  ["fastapi", "UP means StatLite can collect FastAPI metrics. Application health is unavailable."],
  ["django", "UP means StatLite can collect Django metrics. Application health is unavailable."],
  ["flask", "UP means StatLite can collect Flask metrics. Application health is unavailable."],
  ["express", "UP means StatLite can collect Express metrics. Application health is unavailable."],
  ["hono", "UP means StatLite can collect Hono metrics. Application health is unavailable."],
  ["fastify", "UP means StatLite can collect Fastify metrics. Application health is unavailable."],
]);

function targetPresentation(target) {
  const latest = (target && target.latest) || {};
  const monitor = (target && target.status) || {};
  const result = latest.result || {};
  const rawHealth = String(result.health_status || "").trim();
  const normalizedHealth = rawHealth.toUpperCase();
  const latestStatus = String(latest.status || "").trim().toLowerCase();
  const currentFailure = latestStatus === "error" || (monitor.consecutive_poll_failures || 0) > 0;
  const reportingState = latestStatus === "ok" && !currentFailure
    ? "Reporting"
    : currentFailure
      ? "Unavailable"
      : "Not reporting";
  const targetType = String(((target || {}).metadata || {}).type || "").toLowerCase();
  const springHealthUnknown = targetType === "spring" && reportingState === "Reporting" && !rawHealth &&
    (result.events || []).some((event) => event.type === "health_fetch_failed");

  let label = reportingState === "Reporting" ? "UP" : reportingState === "Unavailable" ? "DOWN" : reportingState;
  let tone = reportingState === "Reporting" ? "ok" : reportingState === "Unavailable" ? "bad" : "warn";
  let healthDetail = "";
  if (currentFailure) {
    label = "DOWN";
    tone = "bad";
  } else if (normalizedHealth === "UP") {
    label = "UP";
    tone = "ok";
  } else if (normalizedHealth === "OK") {
    label = "UP";
    tone = "ok";
  } else if (["DOWN", "ERROR", "OUT_OF_SERVICE"].includes(normalizedHealth)) {
    label = "Unhealthy";
    tone = "bad";
    healthDetail = rawHealth;
  } else if (rawHealth) {
    label = rawHealth;
    tone = "warn";
  } else if (springHealthUnknown) {
    label = "Health unknown";
    tone = "neutral";
  }

  const collectionExplanation = collectionExplanations.get(targetType);
  const statusExplanation = collectionExplanation || (springHealthUnknown
    ? "StatLite collected metrics but could not retrieve Spring Actuator health."
    : "");
  const statusDescription = statusExplanation
    ? (collectionExplanation ? "Collection status: " : "App status: ") + label + ". " + statusExplanation
    : currentFailure
      ? "App status: DOWN because StatLite cannot currently collect from the application" + (rawHealth ? "; last reported application health: " + rawHealth : "")
      : rawHealth
        ? "App status: " + label + " based on application-reported health" + (healthDetail ? " (" + healthDetail + ")" : "")
        : reportingState === "Reporting"
          ? "App status: UP based on successful metrics collection; no explicit application health signal is available"
          : "App status: " + reportingState + "; no explicit application health signal is available";
  return {
    label,
    tone,
    statusExplanation,
    accessibleLabel: statusDescription + "; reporting status: " + reportingState,
    selectorSuffix: presentationSymbol(tone) + " " + label + (healthDetail && label === "Unhealthy" ? " (" + healthDetail + ")" : ""),
    reportingState,
    reporting: reportingState === "Reporting",
    authoritativeHealth: rawHealth !== "",
    rawHealth
  };
}

function presentationSymbol(tone) {
  if (tone === "ok") return "\u{1F7E2}";
  if (tone === "bad") return "\u{1F534}";
  return "\u{26AA}";
}

function renderApplicationStatus(presentation) {
  const status = document.getElementById("app-status");
  status.innerHTML = '<span class="pill ' + presentation.tone + '">' + escapeHTML(presentation.label) + '</span>';
  status.title = presentation.accessibleLabel;
  status.setAttribute("aria-label", presentation.accessibleLabel);

  const tooltip = document.getElementById("app-status-tooltip");
  if (presentation.statusExplanation) {
    tooltip.textContent = presentation.statusExplanation;
  } else if (presentation.reportingState === "Unavailable") {
    tooltip.textContent = "StatLite cannot currently collect from the application." +
      (presentation.authoritativeHealth ? " Last reported application health: " + presentation.rawHealth + "." : "");
  } else if (!presentation.authoritativeHealth) {
    tooltip.textContent = presentation.reporting
      ? "No explicit application health signal is available. UP is based on successful metrics collection."
      : "No explicit application health signal is available. StatLite has not completed a poll.";
  } else if (presentation.rawHealth.toUpperCase() !== presentation.label.toUpperCase() && presentation.rawHealth.toUpperCase() !== "OK") {
    tooltip.textContent = "Application reported " + presentation.rawHealth + ", shown as " + presentation.label +
      ". Collection status: " + presentation.reportingState + ".";
  } else {
    const reportedHealth = presentation.rawHealth.toUpperCase() === "OK" ? "UP" : presentation.rawHealth;
    tooltip.textContent = (reportedHealth === "UP" ? "UP means the application reported positive health" : "Application reported " + reportedHealth) +
      ". Collection status: " + presentation.reportingState + ".";
  }
}

function renderDatabaseHealth(value) {
  const rawHealth = String(value || "").trim();
  const health = document.getElementById("db-health");
  health.innerHTML = rawHealth
    ? pillHTML(rawHealth)
    : '<span class="pill neutral">Not reported</span>';
  const label = rawHealth
    ? "Database health reported by the target: " + rawHealth
    : "Database health was not reported by this integration.";
  health.title = label;
  health.setAttribute("aria-label", label);
}

function renderPollStatus(monitor) {
  const status = document.getElementById("poll-status-state");
  const time = document.getElementById("poll-status-time");
  const error = document.getElementById("poll-error");
  const lastSuccess = document.getElementById("poll-last-success");
  const failed = (monitor.consecutive_poll_failures || 0) > 0;
  const when = formatDateTime(monitor.last_poll_at);

  if (failed) {
    status.textContent = "Failed";
    status.className = "poll-status-state bad";
    time.textContent = when;
    const summary = monitor.last_poll_error_summary || "Poll failed";
    error.textContent = summary;
    error.title = summary;
    error.hidden = false;
    lastSuccess.textContent = monitor.last_successful_poll_at
      ? "Last success: " + formatDateTime(monitor.last_successful_poll_at)
      : "No successful poll yet";
    lastSuccess.hidden = false;
    return;
  }

  status.textContent = monitor.last_poll_at ? "Successful" : "Not yet polled";
  status.className = monitor.last_poll_at ? "poll-status-state ok" : "poll-status-state";
  time.textContent = monitor.last_poll_at ? when : "";
  error.textContent = "";
  error.title = "";
  error.hidden = true;
  lastSuccess.textContent = "";
  lastSuccess.hidden = true;
}

function renderRestart(summary) {
  const targetType = (summary.selected_target || {}).type;
  if (targetType === "caddy" || targetType === "traefik") {
    setText("restart-detected", "Unavailable");
    return;
  }
  switch (summary.latest_restart_status) {
    case "found":
      setText("restart-detected", formatDateTime(summary.latest_restart));
      break;
    case "none":
      setText("restart-detected", "None");
      break;
    case "invalid_range":
      setText("restart-detected", "Invalid range");
      break;
    case "unavailable":
      setText("restart-detected", "Unavailable");
      break;
    default:
      setText("restart-detected", formatDateTime(summary.latest_restart));
  }
}

function renderTargetContext(targets, selected, integration) {
  const select = document.getElementById("target-select");
  const multiple = targets.length > 1;
  const selectedSummary = targets.find((target) => (target.metadata || {}).name === selected.name) || {};
  renderSelectedTarget(selected, selectedSummary, integration);
  document.getElementById("target-name").classList.toggle("hidden", multiple);
  select.classList.toggle("hidden", !multiple);

  if (!multiple) return;

  select.innerHTML = "";
  targets.forEach((target) => {
    const metadata = target.metadata || {};
    const presentation = targetPresentation(target);
    const option = document.createElement("option");
    option.value = metadata.name || "";
    option.dataset.type = metadata.type || "";
    option.selected = option.value === selected.name;
    option.textContent = (metadata.name || "Unnamed target") + "  " + presentation.selectorSuffix;
    select.appendChild(option);
  });
}

function renderSelectedTarget(selected, selectedSummary, integration) {
  const name = selected.name || "Unavailable";
  const endpoint = selected.endpoint || "Endpoint unavailable";
  const selectedPresentation = targetPresentation(selectedSummary);
  const targetStatus = document.getElementById("target-status");

  targetStatus.className = "target-status " + selectedPresentation.tone;
  targetStatus.title = selectedPresentation.accessibleLabel;
  targetStatus.setAttribute("aria-label", selectedPresentation.accessibleLabel);
  document.getElementById("target-name").textContent = name;
  document.getElementById("target-endpoint").textContent = endpoint;
  document.getElementById("target-endpoint").title = endpoint;
  renderIntegrationContext(selected.type, integration);
  const targetTypeNote = document.getElementById("target-type-note");
  targetTypeNote.hidden = !["caddy", "traefik"].includes(String(selected.type || "").toLowerCase());
  targetTypeNote.textContent = targetTypeNote.hidden ? "" : "For deeper application metrics, you can configure a direct StatLite integration.";
}

function intervalTitle(series, index, extendedField) {
  return formatIntervalTitle(tooltipInterval(series, index, extendedField));
}

function tooltipInterval(series, index, extendedField) {
  const point = series?.points?.[index];
  if (typeof point?.timestamp !== "string") return {};
  const time = Date.parse(point.timestamp);
  if (!Number.isFinite(time)) return {};
  const width = series.bucket_ms;
  if (width != null && (!Number.isSafeInteger(width) || width < 0)) return { observed: point.timestamp };
  // A clipped first bucket still ends on the original UTC grid.
  const start = width ? time : Date.parse(series.points[index - 1]?.timestamp);
  const end = width ? Math.min((Math.floor(time / width) + 1) * width, Date.parse(series.end)) : time;
  if (!(start < end)) return { observed: point.timestamp };
  return { start, end, width, extended: extendedField && point[extendedField] };
}

function formatIntervalTitle({ start, end, width, extended, observed }) {
  if (start == null) return observed ? "Observed " + formatDateTime(observed) : "";
  const from = new Date(start);
  const to = new Date(end);
  const options = { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" };
  if (!width || start % 60000 || end % 60000) options.second = "2-digit";
  if (from.getFullYear() !== to.getFullYear()) options.year = "numeric";
  let range;
  if (from.getTimezoneOffset() !== to.getTimezoneOffset()) {
    try {
      const formatter = new Intl.DateTimeFormat([], { ...options, timeZoneName: "shortOffset" });
      range = formatter.format(from) + " – " + formatter.format(to);
    } catch {
      // Older engines still include numeric offsets in Date.toString().
      range = from.toString() + " – " + to.toString();
    }
  } else {
    const formatter = new Intl.DateTimeFormat([], options);
    range = formatter.formatRange?.(from, to) ?? formatter.format(from) + " – " + formatter.format(to);
  }
  return extended ? range + " (extended interval)" : range;
}

function renderSeries(series) {
  for (const chart of [state.charts.requests, state.charts.errors, state.charts.latency]) {
    chart.$series = series;
  }
  const points = series.points || [];
  const settings = document.getElementById("dashboard")?.dataset;
  const bucketIntervals = { "24h": "5 min", "7d": "30 min", "30d": "2h", "90d": "6h" };
  const bucketInterval = settings?.rawSeries === "true" ? null : bucketIntervals[state.range];
  const pollingInterval = settings?.pollingInterval;
  const configuredInterval = pollingInterval ? " (" + pollingInterval + " configured interval)" : "";
  const countInterval = bucketInterval
    ? "(" + bucketInterval + " nominal interval)"
    : "since previous poll" + configuredInterval;
  setText("requests-interval", countInterval + ".");
  setText("errors-interval", countInterval + ".");
  const labels = formatTicks(points);
  updateChart(state.charts.requests, labels, [points.map((point) => point.requests)]);
  updateChart(state.charts.errors, labels, [
    points.map((point) => point.http_404),
    points.map((point) => point.http_4xx),
    points.map((point) => point.http_5xx)
  ]);
  updateChart(state.charts.latency, labels, [points.map((point) => point.average_latency_seconds == null ? null : point.average_latency_seconds * 1000)]);
  const cpuCores = series.cpu_unit === "cores";
  const runtimeChart = state.charts.runtime;
  runtimeChart.data.datasets[1].unit = cpuCores ? "cores" : "percent";
  runtimeChart.options.scales.y1.title.text = cpuCores ? "cores" : "%";
  const cpuNotes = [];
  if (series.cpu_unit_assumed) cpuNotes.push("Historical CPU samples without units use the current target integration's unit; older samples may be inaccurate if the integration changed.");
  if (series.cpu_unit_conflict) cpuNotes.push("CPU samples with conflicting units omitted.");
  document.getElementById("runtime-note").textContent = cpuNotes.join(" ");
  updateChart(runtimeChart, labels, [
    points.map((point) => point.heap_used_bytes == null ? null : point.heap_used_bytes / 1024 / 1024),
    points.map((point) => point.process_cpu_usage == null ? null : point.process_cpu_usage * (cpuCores ? 1 : 100))
  ]);
  updateChart(state.charts.hostRuntime, labels, [
    points.map((point) => bytesToGB(point.host_memory_used_bytes)),
    points.map((point) => bytesToGB(point.host_memory_total_bytes)),
    points.map((point) => point.host_cpu_usage == null ? null : point.host_cpu_usage * 100)
  ]);
  updateChart(state.charts.hostDisk, labels, [
    points.map((point) => bytesToGB(point.host_disk_used_bytes)),
    points.map((point) => bytesToGB(point.host_disk_total_bytes))
  ]);

  const capabilities = detectCapabilities(points);
  setSectionVisible("metrics-section", capabilities.application || capabilities.process || Boolean(series.cpu_unit_conflict));
  setSectionVisible("application-heading", capabilities.application);
  setSectionVisible("application-section", capabilities.application);
  setSectionVisible("process-section", capabilities.process || Boolean(series.cpu_unit_conflict));
  setSectionVisible("host-section", capabilities.host);
  setSectionVisible("host-runtime-chart-card", capabilities.hostCPU || capabilities.hostMemory);
  setSectionVisible("host-disk-chart-card", capabilities.hostDisk);
  setNote("requests-note", capabilities.requests);
  setNote("errors-note", capabilities.errors);
  setNote("latency-note", capabilities.latency);
}

// Retain displayed charts if a periodic refresh temporarily returns no points
// for the same target and range. A target or range change still renders its
// empty state normally.
function shouldRenderSeries(query, series) {
  return (series.points || []).length > 0 || state.renderedSeriesQuery !== query;
}

function detectCapabilities(points) {
  const requests = points.some((point) => point.requests != null);
  const errors = points.some((point) => point.http_404 != null || point.http_4xx != null || point.http_5xx != null);
  const latency = points.some((point) => point.average_latency_seconds != null);
  const process = points.some((point) => point.heap_used_bytes != null || point.process_cpu_usage != null);
  const hostCPU = points.some((point) => point.host_cpu_usage != null);
  const hostMemory = points.some((point) => point.host_memory_used_bytes != null || point.host_memory_total_bytes != null);
  const hostDisk = points.some(validDiskPoint);
  return { requests, errors, latency, process, hostCPU, hostMemory, hostDisk, application: requests || errors || latency, host: hostCPU || hostMemory || hostDisk };
}

function setSectionVisible(id, visible) {
  document.getElementById(id).hidden = !visible;
}

function validDiskPoint(point) {
  return Number.isFinite(point.host_disk_used_bytes) &&
    Number.isFinite(point.host_disk_total_bytes) &&
    point.host_disk_used_bytes >= 0 && point.host_disk_total_bytes > 0 &&
    point.host_disk_used_bytes <= point.host_disk_total_bytes;
}

function setCurrentResourceNote(id, point, label) {
  const note = document.getElementById(id);
  note.textContent = formatCurrentResource(point, label);
}

function formatCurrentResource(point, label) {
  if (!point) return "No data";
  return label + " — " + formatBytes(point.used_bytes) + " / " + formatBytes(point.total_bytes) + " · " + formatValue(point.usage * 100, "percent");
}

function bytesToGB(value) {
  return value == null ? null : value / 1024 / 1024 / 1024;
}

function updateChart(chart, labels, values) {
  chart.data.labels = labels;
  values.forEach((datasetValues, index) => {
    const dataset = chart.data.datasets[index];
    dataset.data = datasetValues;
    let radii;
    datasetValues.forEach((value, i) => {
      if (Number.isFinite(value) && !Number.isFinite(datasetValues[i - 1]) && !Number.isFinite(datasetValues[i + 1])) {
        radii ??= new Array(datasetValues.length).fill(0);
        radii[i] = 3;
      }
    });
    dataset.pointRadius = radii ?? 0;
  });
  chart.update();
}

function renderEvents(events) {
  const root = document.getElementById("events");
  const openGroupKeys = openEventGroupKeys(root);
  root.innerHTML = "";
  if (!events || events.length === 0) {
    root.innerHTML = '<div class="empty">No recent events</div>';
    return;
  }
  foldRepeatedEvents(events).forEach((group) => {
    if (group.length === 1) {
      root.appendChild(createEventRow(group[0]));
      return;
    }

    const details = document.createElement("details");
    details.className = "event-group";
    details.dataset.eventKey = eventKey(group[0]);
    details.open = openGroupKeys.has(details.dataset.eventKey);
    const summary = createEventRow(group[0], "summary");
    const count = document.createElement("div");
    count.className = "event-count";
    count.textContent = "\u00d7" + group.length + " occurrences \u00b7 ";
    const expand = document.createElement("span");
    expand.className = "event-action event-action-expand";
    expand.textContent = "Expand";
    count.appendChild(expand);
    const collapse = document.createElement("span");
    collapse.className = "event-action event-action-collapse";
    collapse.textContent = "Collapse";
    count.appendChild(collapse);
    summary.children[2].appendChild(count);
    details.appendChild(summary);

    const occurrences = document.createElement("div");
    occurrences.className = "event-occurrences";
    group.slice(1).forEach((event) => occurrences.appendChild(createEventRow(event)));
    details.appendChild(occurrences);
    root.appendChild(details);
  });
}

function openEventGroupKeys(root) {
  return new Set(Array.from(root.querySelectorAll(".event-group[open]"), (group) => group.dataset.eventKey));
}

function foldRepeatedEvents(events) {
  const eventsByKey = new Map();
  events.forEach((event) => {
    const key = eventKey(event);
    if (!eventsByKey.has(key)) eventsByKey.set(key, []);
    eventsByKey.get(key).push(event);
  });

  const renderedKeys = new Set();
  return events.flatMap((event) => {
    const key = eventKey(event);
    const matches = eventsByKey.get(key);
    if (matches.length < 3) return [[event]];
    if (renderedKeys.has(key)) return [];
    renderedKeys.add(key);
    return [matches];
  });
}

function eventKey(event) {
  return JSON.stringify([event.severity, event.type, event.metric_key, event.message].map((value) => [typeof value, value]));
}

function createEventRow(event, elementName = "div") {
  const row = document.createElement(elementName);
  row.className = "event";
  row.innerHTML = '<div class="event-time"></div><div class="event-kind"></div><div class="event-message"></div>';
  row.children[0].textContent = formatDateTime(event.timestamp);
  row.children[1].textContent = event.severity + " / " + event.type;
  row.children[2].textContent = event.metric_key ? event.metric_key + ": " + event.message : event.message;
  return row;
}

function renderError(error) {
  const status = document.getElementById("app-status");
  const explanation = "App status unavailable because the dashboard API request failed.";
  status.innerHTML = '<span class="pill bad">API error</span>';
  status.title = explanation;
  status.setAttribute("aria-label", explanation);
  document.getElementById("app-status-tooltip").textContent = explanation;
  document.getElementById("latest-json").textContent = String(error);
}

function pillHTML(value) {
  const text = value || "Unknown";
  return '<span class="pill ' + statusTone(text) + '">' + escapeHTML(text) + '</span>';
}

function statusTone(value) {
  const normalized = String(value || "").toUpperCase();
  if (normalized === "UP" || normalized === "OK") return "ok";
  if (normalized === "DOWN" || normalized === "ERROR" || normalized === "OUT_OF_SERVICE") return "bad";
  return "warn";
}

const docsBase = "https://github.com/PVRLabs/statlite/blob/main/docs/";
const goHeap = "currently allocated Go heap";
const pythonHeap = "current traced Python allocations";
const v8Heap = "V8 heap used";
const jvmHeap = "JVM heap used";
const rustRSS = "resident set size (RSS) on Linux";

const metricsV1Recipes = new Map([
  ["bottle", ["Bottle", "integrate/python/bottle.md", pythonHeap]],
  ["fastapi", ["FastAPI", "integrate/python/fastapi.md", pythonHeap]],
  ["django", ["Django", "integrate/python/django.md", pythonHeap]],
  ["express", ["Express", "integrate/node/express.md", v8Heap]],
  ["adonisjs", ["AdonisJS", "integrate/node/adonisjs.md", v8Heap]],
  ["tanstack-start", ["TanStack Start", "integrate/node/tanstack-start.md", v8Heap]],
  ["nextjs", ["Next.js", "integrate/node/nextjs.md", v8Heap]],
  ["vue-nuxt", ["Vue/Nuxt", "integrate/node/vue-nuxt.md", v8Heap]],
  ["net-http", ["Go net/http", "integrate/go/net-http.md", goHeap, true]],
  ["gin", ["Gin", "integrate/go/gin.md", goHeap, true]],
  ["axum", ["Axum", "integrate/rust/axum.md", rustRSS]],
  ["actix-web", ["Actix Web", "integrate/rust/actix-web.md", rustRSS]],
  ["javalin", ["Javalin", "integrate/java/javalin.md", jvmHeap]],
  ["statlite-self-monitoring", ["StatLite self-monitoring", "configuration.md#statlite-self-monitoring", goHeap]]
]);

const nativeRuntime = new Map([
  ["spring", ["Spring Boot", "percent", jvmHeap]],
  ["quarkus", ["Quarkus", "percent", jvmHeap]],
  ["micronaut", ["Micronaut", "percent", jvmHeap]],
  ["django", ["Django", "cores", null]],
  ["fastapi", ["FastAPI", "cores", null]],
  ["flask", ["Flask", "cores", null]],
  ["express", ["Express", "cores", v8Heap]],
  ["fastify", ["Fastify", "cores", v8Heap]],
  ["hono", ["Hono", "cores", v8Heap]],
  ["laravel", ["Laravel"]],
  ["caddy", ["Caddy"]],
  ["traefik", ["Traefik"]]
]);

function capitalizeIntegrationLabel(label) {
  return label.replace(/^[a-z]/, first => first.toUpperCase());
}

function renderIntegrationContext(type, integration) {
  const key = String(type || "").toLowerCase();
  const metricsV1 = key === "statlite-metrics";
  const recipe = metricsV1 ? metricsV1Recipes.get(integration) : undefined;
  const native = nativeRuntime.get(key);
  let label = native?.[0] || (type ? capitalizeIntegrationLabel(String(type)) : "target");
  let suffix = "";
  let explanation = targetTypeHelp(key);
  let runtime = runtimeHelp();
  let guide = native ? "targets/" + key + ".md" : "";

  if (metricsV1) {
    label = "StatLite Metrics v1";
    guide = "integrate/README.md";
    if (recipe) {
      const [framework, path, memory, estimatedCPU] = recipe;
      label = framework;
      suffix = " · Metrics v1";
      explanation = integration === "statlite-self-monitoring"
        ? "Monitors StatLite through its built-in Metrics v1 endpoint."
        : "Collects metrics from " + framework + " through a StatLite Metrics v1 endpoint.";
      runtime = (estimatedCPU ? "Estimated CPU" : "CPU") + " usage in cores. Memory is " + memory + ".";
      guide = path;
    } else if (typeof integration === "string" && integration.length > 0) {
      label = capitalizeIntegrationLabel(integration);
      suffix = " · Metrics v1";
      guide = "";
    }
  } else if (native) {
    const [, cpu, memory] = native;
    runtime = !cpu ? "Process CPU and memory are unavailable."
      : (cpu === "cores" ? "CPU usage in cores." : "CPU usage as a percentage.") +
        (memory ? " Memory is " + memory + "." : " Runtime memory is unavailable.");
  }

  const link = document.getElementById("target-type-link");
  link.textContent = label;
  if (guide) link.setAttribute("href", docsBase + guide);
  else link.removeAttribute("href");
  document.getElementById("target-type-suffix").textContent = suffix;
  document.getElementById("target-type-help").textContent = explanation;
  document.getElementById("runtime-tooltip").textContent = runtime;
}

function targetTypeHelp(value) {
  switch (String(value || "").toLowerCase()) {
  case "spring":
    return "Collects Spring Boot metrics and health from Actuator.";
  case "caddy":
    return "Monitors HTTP requests for one exact host through Caddy. Response time is measured at Caddy; application health and resources are unavailable.";
  case "traefik":
    return "Monitors HTTP requests for one Traefik service. Response time is measured at Traefik. Backend health and resources are unavailable.";
  case "django":
    return "Collects Django metrics from its Prometheus exporter. Average latency requires a separate metrics listener.";
  case "hono":
    return "Collects request metrics from one Hono process.";
  case "fastify":
    return "Collects Fastify route metrics. Unmatched URLs require exporter configuration.";
  case "express":
    return "Collects Express metrics from its Prometheus exporter.";
  case "flask":
    return "Collects Flask metrics from its Prometheus exporter.";
  case "laravel":
    return "Collects Laravel request counts, HTTP errors, and average latency from the Saimaz Prometheus exporter.";
  case "fastapi":
    return "Collects FastAPI metrics from its Prometheus exporter. CPU and restart detection require process metrics.";
  case "quarkus":
    return "Collects Quarkus metrics and reports application health when available.";
  case "micronaut":
    return "Collects Micronaut metrics and reports application health when available.";
  case "statlite-metrics":
    return "Monitors an app that exposes metrics in StatLite’s standard format.";
  default:
    return "Collector details are unavailable for this target type.";
  }
}

function runtimeHelp() {
  return "CPU usage and runtime memory reported by the target. Their exact measurements depend on the integration and may differ from OS process CPU and total process memory.";
}

function setText(id, value) {
  document.getElementById(id).textContent = value || "Unknown";
}

function setNote(id, available) {
  document.getElementById(id).textContent = available ? "" : "No data";
}

function escapeHTML(value) {
  return String(value).replace(/[&<>"']/g, (char) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;"
  }[char]));
}

function formatDateTime(value) {
  if (!value) return "Unknown";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "Unknown";
  return date.toLocaleString([], { month: "short", day: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit" });
}

function formatTicks(points) {
  if (!points.length) return [];
  const options = ["7d", "30d", "90d"].includes(state.range)
    ? { month: "short", day: "2-digit", hour: "2-digit" }
    : { hour: "2-digit", minute: "2-digit" };
  const formatter = new Intl.DateTimeFormat([], options);
  return points.map((point) => {
    const date = new Date(point.timestamp);
    return Number.isNaN(date.getTime()) ? "" : formatter.format(date);
  });
}

function formatValue(value, unit) {
  if (value == null || !Number.isFinite(value)) return "Unknown";
  if (unit === "ms") return value.toFixed(0) + " ms";
  if (unit === "seconds") return value.toFixed(3) + " s";
  if (unit === "percent") return value.toFixed(1) + "%";
  if (unit === "cores") return value.toFixed(2) + " cores";
  if (unit === "mb") return value.toFixed(1) + " MB";
  if (unit === "gb") return value.toFixed(1) + " GB";
  return Number.isInteger(value) ? String(value) : value.toFixed(2);
}

function formatBytes(value) {
  if (value == null || !Number.isFinite(value)) return "Unknown";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let size = value;
  let unit = 0;
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024;
    unit++;
  }
  return (unit === 0 ? String(Math.round(size)) : size.toFixed(1)) + " " + units[unit];
}

function initializeFromURL() {
  const params = new URLSearchParams(window.location.search);
  const target = params.get("target");
  const range = params.get("range");
  if (target) state.target = target;
  if (["1h", "24h", "7d", "30d", "90d"].includes(range)) state.range = range;
  renderRangeSelection();
}

function refreshWhenVisible(includeAttention = true, forceHistory = true) {
  if (document.hidden) return;
  return refresh(includeAttention, forceHistory);
}

function initDashboard() {
  state.attentionEnabled = document.getElementById("attention-strip") !== null;
  attachInteractions();
  initializeFromURL();
  buildCharts();
  document.addEventListener("visibilitychange", () => refreshWhenVisible());
  refreshWhenVisible();
}

const dashboardTestHooks = { intervalTitle, buildCharts, detectCapabilities, dismissAttention, foldRepeatedEvents, formatBytes, formatCurrentResource, formatValue, hasUsableSeries, initDashboard, nextRefreshDelay, openEventGroupKeys, refresh, refreshWhenVisible, renderApplicationStatus, renderAttention, renderDatabaseHealth, renderError, renderFooterSummary, renderPollStatus, renderRangeSelection, renderSeries, renderSummary, renderTargetContext, runtimeHelp, shouldRenderSeries, state, targetPresentation, targetTypeHelp, updateChart, validDiskPoint };
if (typeof module !== "undefined" && module.exports) module.exports = dashboardTestHooks;
if (typeof document !== "undefined") initDashboard();
