const { test } = require("node:test");
const assert = require("node:assert/strict");
const views = require("./navigation.js");
const { describe, metric, matches, refresher } = require("./overview.js");

test("explicit URLs take precedence over stored preferences", () => {
  const names = ["first", "24-Hour Overview", "a & b"];
  const resolve = (search, saved, pathname = "/") =>
    views.resolve(names, { search, pathname }, saved, "7d");
  assert.equal(resolve("", { overview: true }).overview, true);
  assert.equal(resolve("", { target: "removed" }).target, "first");
  assert.equal(resolve("", { target: names[1] }).target, names[1]);
  assert.deepEqual(resolve("?range=24h", { overview: true }),
    { target: "first", overview: false, range: "24h" });
  assert.deepEqual(resolve("?target=24-Hour+Overview", { overview: true }),
    { target: names[1], overview: false, range: "7d" });
  assert.equal(resolve("?range=bad").range, "1h");
  assert.equal(resolve("", { target: names[1] }, "/overview").overview, true);
  assert.equal(resolve("?range=30d", null, "/overview").range, "30d");
  assert.equal(views.resolve([], { pathname: "/" }, { overview: true }).overview, false);
  assert.equal(views.dashboardURL(names[2], "7d"), "/?target=a+%26+b&range=7d");
});

test("returning to the overview preserves the most recent dashboard range", t => {
  const original = Object.getOwnPropertyDescriptor(global, "localStorage");
  const values = new Map();
  Object.defineProperty(global, "localStorage", { configurable: true, value: {
    getItem: key => values.get(key),
    setItem: (key, value) => values.set(key, value)
  } });
  t.after(() => {
    if (original) Object.defineProperty(global, "localStorage", original);
    else delete global.localStorage;
  });
  views.save("app", "7d");
  views.save(null);
  views.save("app", "30d");
  views.save(null);
  assert.equal(views.resolve(["app"], { pathname: "/overview" }).range, "30d");
});

test("navigation works with blocked or corrupt local storage", t => {
  const original = Object.getOwnPropertyDescriptor(global, "localStorage");
  t.after(() => {
    if (original) Object.defineProperty(global, "localStorage", original);
    else delete global.localStorage;
  });
  for (const getItem of [() => "{", () => { throw new Error("blocked"); }]) {
    Object.defineProperty(global, "localStorage", { configurable: true, value: { getItem } });
    assert.equal(views.save(null, "30d"), false);
    assert.deepEqual(views.resolve(["first"], { pathname: "/" }),
      { target: "first", overview: false, range: "1h" });
  }
});

test("overview details distinguish partial, zero, missing and extended measurements", () => {
  const hour = {
    Start: "2026-12-28T12:00:00Z", End: "2026-12-28T13:00:00Z", InProgress: true,
    Status: "red", Reasons: { Application: true, Errors: true, Missing: true },
    Errors: { Total: 1, Requests: 100, Partial: true, Extended: true },
    Latency: { Total: 0, Requests: 0 }
  };
  const text = describe("app", hour).join("");
  assert.match(describe("app", { ...hour, Status: "gray" }).join(""), /– Insufficient data/);
  for (const fragment of ["Unhealthy", "In progress", "Application reported unhealthy", "5xx errors",
    "missing", "1 of 100 requests (1%) (partial)", "Extended interval", "Average latency: Unavailable"]) {
    assert.ok(text.includes(fragment), fragment);
  }
  assert.equal(metric({ Total: 0, Requests: 100 }, true), "0%");
  assert.equal(metric({ Total: 1, Requests: 10 }, false), "100 ms");
});

test("hour descriptions repeat the local date only across midnight", () => {
  const heading = start => describe("app", {
    Start: start, End: new Date(start.getTime() + 3600000),
    Status: "gray", Reasons: {}, Errors: {}, Latency: {}
  })[0];
  assert.equal(heading(new Date(2026, 10, 25, 7)).split(", ").length, 2);
  assert.equal(heading(new Date(2026, 10, 25, 23)).split(", ").length, 3);
});

test("selection follows only the same target and UTC interval across rollover", () => {
  const selection = { target: "app", start: 23, end: 24 };
  const find = (target, shift) => Array.from({ length: 24 }, (_, i) =>
    ({ Start: i + shift, End: i + shift + 1 })).findIndex(hour => matches(selection, target, hour));
  assert.equal(find("app", 0), 23);
  assert.equal(find("app", 1), 22);
  assert.equal(find("other", 0), -1);
  assert.equal(find("app", 24), -1);
  assert.equal(matches(selection, "app", { Start: 23, End: 25 }), false);
});

test("overview skips hidden and overlapping loads and recovers from initial and background timeouts", async t => {
  const original = global.document;
  global.document = { hidden: true };
  t.after(() => { global.document = original; });
  let now = 1000;
  let timer;
  t.mock.method(Date, "now", () => now);
  t.mock.method(global, "setTimeout", (callback, delay) => { timer = { callback, delay }; });
  t.mock.method(global, "clearTimeout", () => { timer = null; });
  const requests = [], rendered = [], stale = [];
  const refresh = refresher(signal => new Promise((resolve, reject) => {
    signal.addEventListener("abort", () => reject(signal.reason));
    requests.push({ resolve, signal });
  }),
    value => rendered.push(value), loaded => stale.push(loaded));
  await refresh();
  assert.equal(requests.length, 0);
  document.hidden = false;
  for (const value of [null, "first", null, "second"]) {
    const pending = refresh();
    await refresh();
    assert.equal(requests.length, 1);
    const request = requests.shift();
    if (value) request.resolve(value);
    else {
      assert.equal(timer.delay, 30000);
      timer.callback();
      assert.equal(request.signal.aborted, true);
    }
    await pending;
    assert.equal(timer.delay, 300000);
    now += 1000;
    document.hidden = true;
    await refresh();
    assert.equal(timer, null);
    document.hidden = false;
    await refresh();
    assert.equal(requests.length, 0);
    assert.equal(timer.delay, 299000);
    now += 299000;
  }
  assert.deepEqual(stale, [false, true]);
  assert.deepEqual(rendered, ["first", "second"]);
});
