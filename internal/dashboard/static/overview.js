const conditions = {
  green: ["•", "No issues"],
  yellow: ["!", "Warning"],
  red: ["×", "Unhealthy"],
  gray: ["–", "Insufficient data"]
};
const explanations = {
  Application: "Application reported unhealthy.",
  Dependency: "Dependency reported unhealthy.",
  Collection: "Collection failed.",
  Restart: "Restart detected.",
  Errors: "HTTP 5xx errors detected.",
  Latency: "Elevated average latency.",
  CPU: "Sustained high CPU usage.",
  Memory: "Sustained high memory usage.",
  Disk: "Sustained high disk usage.",
  Missing: "Observations are missing."
};
const extendedNote = "Extended interval. The full change goes to the later poll and may include earlier traffic.";
const clock = new Intl.DateTimeFormat([], { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
const date = new Intl.DateTimeFormat([], { month: "short", day: "numeric" });
const time = value => clock.format(new Date(value));
const stamp = value => date.format(new Date(value)) + ", " + time(value);
const number = new Intl.NumberFormat([], { maximumSignificantDigits: 3 });

function metric(ratio, errors, detail = false) {
  const { Total, Requests, Partial, Extended } = ratio;
  const value = Total / Requests;
  if (!(Requests > 0) || !Number.isFinite(value)) return "Unavailable";
  let label;
  if (errors) {
    label = number.format(value * 100) + "%";
    if (detail) label = Total + " of " + Requests + " requests (" + label + ")";
  } else {
    label = value >= 1 ? number.format(value) + " s" : number.format(value * 1000) + " ms";
  }
  if (Partial) label += " (partial)";
  if (Extended) label += " *";
  return label;
}

function describe(target, hour) {
  const sameDay = new Date(hour.Start).toDateString() === new Date(hour.End).toDateString();
  const [symbol, status] = conditions[hour.Status];
  const reasons = Object.keys(explanations).filter(key => hour.Reasons[key]).map(key => explanations[key]);
  const heading = target + " · " + stamp(hour.Start) + " – " + (sameDay ? time(hour.End) : stamp(hour.End));
  const body = [
    status + (hour.InProgress ? " · In progress" : ""),
    reasons.join(" "),
    "5xx: " + metric(hour.Errors, true, true) + " · Average latency: " + metric(hour.Latency, false),
    hour.Errors.Extended || hour.Latency.Extended ? "* " + extendedNote : ""
  ].filter(Boolean).join("\n");
  return [heading + "\n", symbol, " " + body];
}

function matches(selection, target, hour) {
  return selection?.target === target && selection.start === hour.Start && selection.end === hour.End;
}

function refresher(load, render, failed) {
  const interval = 5 * 60 * 1000;
  let busy = false;
  let loaded = false;
  let due = 0;
  let timer;
  return async function refresh() {
    if (busy) return;
    clearTimeout(timer);
    if (document.hidden) return;
    const now = Date.now();
    if (now < due) {
      timer = setTimeout(refresh, due - now);
      return;
    }
    due = now + interval;
    busy = true;
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 30000);
    try {
      render(await load(controller.signal));
      loaded = true;
    } catch {
      failed(loaded);
    } finally {
      clearTimeout(timeout);
      busy = false;
      if (!document.hidden) timer = setTimeout(refresh, Math.max(0, due - Date.now()));
    }
  };
}

function node(tag, cls, text = "") {
  const el = document.createElement(tag);
  el.className = cls;
  el.textContent = text;
  return el;
}

function startOverview() {
  viewNavigation.attachHelp();
  const select = document.getElementById("target-select");
  let names = viewNavigation.names();
  let range;
  function syncRange() {
    range = viewNavigation.resolve(names, location).range;
    document.querySelectorAll(".row a").forEach(link => {
      link.href = viewNavigation.dashboardURL(link.textContent, range);
    });
  }
  function activate() {
    select.value = "";
    viewNavigation.save(null);
    syncRange();
  }
  viewNavigation.picker(select, names, "");
  activate();
  window.addEventListener("pageshow", event => {
    if (event.persisted) activate();
  });
  window.addEventListener("storage", event => {
    if (event.key === "statlite.range" || event.key === null) syncRange();
  });
  select.addEventListener("change", () => {
    if (select.value) location.assign(viewNavigation.dashboardURL(select.value, range));
  });

  const message = document.getElementById("message");
  const snapshot = document.getElementById("snapshot");
  const tip = document.getElementById("tip");
  const details = node("div", "details");
  details.setAttribute("aria-live", "polite");
  const narrow = matchMedia("(max-width: 900px)");
  let selection;
  let active;

  function choose(button, target, hour) {
    active?.setAttribute("aria-pressed", "false");
    active = button;
    selection = { target, start: hour.Start, end: hour.End };
    active.setAttribute("aria-pressed", "true");
    details.textContent = button.getAttribute("aria-label");
    placeDetails();
  }

  function placeDetails() {
    if (active) (narrow.matches ? active.closest(".row") : snapshot).append(details);
  }
  narrow.addEventListener("change", placeDetails);

  function hideTip() { tip.hidden = true; }
  window.addEventListener("scroll", hideTip);
  document.addEventListener("keydown", event => {
    if (event.key === "Escape") hideTip();
  });

  function cell(target, hour) {
    const button = node("button", "cell " + hour.Status, conditions[hour.Status][0]);
    if (hour.InProgress) button.classList.add("current");
    const [heading, symbol, body] = describe(target, hour);
    button.setAttribute("aria-label", heading + symbol + body);
    button.setAttribute("aria-pressed", "false");
    function showTip() {
      const rect = button.getBoundingClientRect();
      tip.replaceChildren(heading, node("b", hour.Status, symbol), body);
      tip.hidden = false;
      tip.style.left = Math.max(8, Math.min(rect.left, innerWidth - tip.offsetWidth - 8)) + "px";
      tip.style.top = (rect.top > tip.offsetHeight + 10 ? rect.top - tip.offsetHeight - 6 : rect.bottom + 6) + "px";
    }
    button.addEventListener("mouseenter", showTip);
    button.addEventListener("mouseleave", hideTip);
    button.addEventListener("focus", showTip);
    button.addEventListener("blur", hideTip);
    button.addEventListener("click", () => {
      hideTip();
      choose(button, target, hour);
    });
    button.dataset.start = hour.Start;
    button.dataset.target = target;
    return button;
  }

  const legend = node("div", "legend");
  for (const [status, [symbol, label]] of Object.entries(conditions)) {
    const key = node("span", "key");
    key.append(node("b", "cell " + status, symbol), label);
    legend.append(key);
  }
  const current = node("span", "key");
  current.append(node("b", "cell current"), "Current hour");
  legend.append(current);

  function render({ At, Rows }) {
    const focused = document.activeElement;
    let restoreFocus;
    const grid = node("div", "grid");
    const header = node("div", "heading");
    const axis = node("div", "axis");
    const hours = Rows[0]?.Hours || [];
    for (const i of [0, 6, 12, 18]) {
      if (hours[i]) axis.append(node("span", "", stamp(hours[i].Start)));
    }
    const last = node("div", "last");
    last.append(node("b", "", "Last hour"), node("span", "", "5xx"), node("span", "", "Avg latency"));
    header.append(node("span", "", "Target"), axis, last);
    grid.append(header);
    let retained;
    let extended = false;
    for (const { Target, LastHour, Hours } of Rows) {
      const row = node("section", "row");
      const link = node("a", "", Target);
      link.href = viewNavigation.dashboardURL(Target, range);
      const summary = node("div", "summary");
      summary.append(node("b", "mobile", "Last hour"));
      for (const errors of [true, false]) {
        const ratio = errors ? LastHour.Errors : LastHour.Latency;
        const value = node("span", ratio.Requests ? "" : "muted", metric(ratio, errors));
        value.prepend(node("span", "mobile", errors ? "5xx " : "Avg latency "));
        summary.append(value);
        extended ||= ratio.Extended;
      }
      const strip = node("div", "strip");
      row.append(link, summary, strip);
      for (let i = 0; i < 24; i += 12) {
        const group = node("div", "half");
        group.append(node("span", "interval", stamp(Hours[i].Start) + " – " + stamp(Hours[i+11].End)));
        for (const hour of Hours.slice(i, i + 12)) {
          const button = cell(Target, hour);
          if (focused?.dataset.target === Target && focused.dataset.start === hour.Start) restoreFocus = button;
          group.append(button);
          if (matches(selection, Target, hour)) retained = { button, Target, hour };
        }
        strip.append(group);
      }
      grid.append(row);
    }
    const note = node("p", "muted", "Last hour covers the rolling hour ending at generation time." +
      (extended ? " * " + extendedNote : ""));
    const zone = new Intl.DateTimeFormat([], { timeZoneName: "short" }).formatToParts(new Date(At))
      .find(part => part.type === "timeZoneName").value;
    hideTip();
    snapshot.replaceChildren(grid, legend, note);
    clearTimeout(loadingTimer);
    message.textContent = "";
    document.getElementById("generated").hidden = false;
    document.getElementById("generated-time").textContent = "Generated " + stamp(At) + "   " + zone;
    if (names.length !== Rows.length || Rows.some((row, i) => row.Target !== names[i])) {
      names = Rows.map(row => row.Target);
      viewNavigation.picker(select, names, "");
    }
    active = null;
    selection = null;
    if (retained) {
      choose(retained.button, retained.Target, retained.hour);
    }
    restoreFocus?.focus({ preventScroll: true });
  }

  let loadingTimer;
  const refresh = refresher(async signal => {
    if (loadingTimer === undefined) {
      loadingTimer = setTimeout(() => { message.textContent = "Loading overview..."; }, 200);
    }
    const response = await fetch("/api/overview", { signal });
    if (!response.ok) throw new Error("Overview unavailable");
    return response.json();
  }, render, loaded => {
    clearTimeout(loadingTimer);
    message.textContent = loaded ? "Refresh failed. Showing the last loaded overview." : "Unable to load overview.";
  });
  document.addEventListener("visibilitychange", refresh);
  refresh();
}

if (typeof module !== "undefined") module.exports = { metric, describe, matches, refresher };
else startOverview();
