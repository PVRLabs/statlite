function createDashboardCharts({ formatDateTime, setText }) {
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

  function buildCharts(charts) {
    charts.requests = new Chart(document.getElementById("requests-chart"), {
      type: "line",
      data: { labels: [], datasets: [{ label: "Requests", unit: "requests", data: [], borderColor: palette.requests, backgroundColor: "rgba(96, 165, 250, 0.12)", ...lineStyle, tension: 0.25, spanGaps: false }] },
      options: chartOptions("requests_extended")
    });
    charts.errors = new Chart(document.getElementById("errors-chart"), {
      type: "line",
      data: { labels: [], datasets: [
        { label: "404", unit: "responses", data: [], borderColor: palette.http404, ...lineStyle, tension: 0.25, spanGaps: false },
        { label: "4xx", unit: "responses", data: [], borderColor: palette.http4xx, ...lineStyle, tension: 0.25, spanGaps: false },
        { label: "5xx", unit: "responses", data: [], borderColor: palette.http5xx, ...lineStyle, tension: 0.25, spanGaps: false }
      ] },
      options: chartOptions("errors_extended")
    });
    charts.latency = new Chart(document.getElementById("latency-chart"), {
      type: "line",
      data: { labels: [], datasets: [{ label: "Latency", unit: "ms", data: [], borderColor: palette.latency, backgroundColor: "rgba(47, 211, 107, 0.12)", ...lineStyle, tension: 0.25, spanGaps: false }] },
      options: latencyOptions()
    });
    charts.runtime = new Chart(document.getElementById("runtime-chart"), {
      type: "line",
      data: { labels: [], datasets: [
        { label: "Runtime memory", unit: "mb", data: [], borderColor: palette.heap, ...lineStyle, yAxisID: "y", tension: 0.25, spanGaps: false },
        { label: "Process CPU", unit: "percent", data: [], borderColor: palette.cpu, ...lineStyle, yAxisID: "y1", tension: 0.25, spanGaps: false }
      ] },
      options: runtimeOptions()
    });
    charts.hostRuntime = new Chart(document.getElementById("host-runtime-chart"), {
      type: "line",
      data: { labels: [], datasets: [
        { label: "RAM used", unit: "gb", data: [], borderColor: palette.heap, ...lineStyle, yAxisID: "y", tension: 0.25, spanGaps: false },
        { label: "RAM total", unit: "gb", data: [], borderColor: palette.ticks, ...lineStyle, borderWidth: 1, borderDash: [5, 4], pointRadius: 0, pointHoverRadius: 4, yAxisID: "y", tension: 0.25, spanGaps: false },
        { label: "Host CPU", unit: "percent", data: [], borderColor: palette.cpu, ...lineStyle, yAxisID: "y1", tension: 0.25, spanGaps: false }
      ] },
      options: resourceOptions()
    });
    charts.hostDisk = diskChart("host-disk-chart");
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

  function renderSeries(charts, series, range, settings) {
    for (const chart of [charts.requests, charts.errors, charts.latency]) {
      chart.$series = series;
    }
    const points = series.points || [];
    const bucketInterval = settings?.rawSeries === "true" ? null : range.bucket;
    const pollingInterval = settings?.pollingInterval;
    const configuredInterval = pollingInterval ? " (" + pollingInterval + " configured interval)" : "";
    const countInterval = bucketInterval
      ? "(" + bucketInterval + " nominal interval)"
      : "since previous poll" + configuredInterval;
    setText("requests-interval", countInterval + ".");
    setText("errors-interval", countInterval + ".");
    const labels = formatTicks(points, range.showDate);
    updateChart(charts.requests, labels, [points.map((point) => point.requests)]);
    updateChart(charts.errors, labels, [
      points.map((point) => point.http_404),
      points.map((point) => point.http_4xx),
      points.map((point) => point.http_5xx)
    ]);
    updateChart(charts.latency, labels, [points.map((point) => point.average_latency_seconds == null ? null : point.average_latency_seconds * 1000)]);
    const cpuCores = series.cpu_unit === "cores";
    const runtimeChart = charts.runtime;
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
    updateChart(charts.hostRuntime, labels, [
      points.map((point) => bytesToGB(point.host_memory_used_bytes)),
      points.map((point) => bytesToGB(point.host_memory_total_bytes)),
      points.map((point) => point.host_cpu_usage == null ? null : point.host_cpu_usage * 100)
    ]);
    updateChart(charts.hostDisk, labels, [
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

  function setNote(id, available) {
    document.getElementById(id).textContent = available ? "" : "No data";
  }

  function formatTicks(points, showDate) {
    if (!points.length) return [];
    const options = showDate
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

  return { intervalTitle, buildCharts, detectCapabilities, formatBytes, formatCurrentResource, formatValue, renderSeries, setCurrentResourceNote, updateChart, validDiskPoint };
}

if (typeof module !== "undefined" && module.exports) module.exports = createDashboardCharts;
