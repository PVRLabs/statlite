const assert = require('node:assert/strict');
const {spawn} = require('node:child_process');
const {once} = require('node:events');
const {mkdtemp, rm, writeFile} = require('node:fs/promises');
const {tmpdir} = require('node:os');
const {join} = require('node:path');
const {test} = require('node:test');
const {setTimeout: delay} = require('node:timers/promises');
const express = require('express');
const bundle = require('express-prom-bundle');

const host = '127.0.0.1';
const port = Number(process.env.STATLITE_PORT || 19090);
const configured = process.env.EXPRESS_PROCESS_METRICS === '1';

async function get(url) {
  return fetch(url, {signal: AbortSignal.timeout(1000)});
}

async function api(route) {
  const response = await get(`http://${host}:${port}/api/${route}?target=express&range=1h`);
  assert.equal(response.status, 200);
  return response.json();
}

async function waitForPoll(process, requests, after = 0) {
  const deadline = Date.now() + 10000;
  let latest, lastNotFound;
  while (Date.now() < deadline) {
    assert.equal(process.exitCode, null, 'StatLite exited');
    assert.equal(process.signalCode, null, 'StatLite was terminated');
    try {
      const response = await get(`http://${host}:${port}/api/latest?target=express&range=1h`);
      // The HTTP listener can respond before the first poll finishes.
      if (response.status === 404) {
        lastNotFound = (await response.text()).trim();
      } else {
        assert.equal(response.status, 200, 'Expected a poll snapshot from /api/latest');
        latest = await response.json();
        if (latest.status === 'ok' && latest.poll_id > after &&
            latest.result.samples?.some(sample => sample.key === 'http_requests_total' && sample.value >= requests)) {
          return latest;
        }
      }
    } catch (error) {
      if (error.cause?.code !== 'ECONNREFUSED') throw error;
    }
    await delay(50);
  }
  assert.fail(`Timed out waiting for ${requests} requests. Latest: ${JSON.stringify(latest)}. Last /api/latest 404: ${JSON.stringify(lastNotFound)}`);
}

async function send(appURL, traffic) {
  for (const [path, status] of traffic) {
    const response = await get(appURL + path);
    assert.equal(response.status, status, path);
    await response.arrayBuffer();
  }
}

async function verifySeries(before, after, expected) {
  const series = await api('series');
  assert(Array.isArray(series?.points), 'Expected /api/series to return a points array');
  const {points} = series;
  const interval = points.filter(point => before < point.poll_id && point.poll_id <= after);
  assert.equal(interval.at(-1)?.poll_id, after);
  for (const [key, count] of Object.entries(expected)) {
    const values = interval.map(point => point[key]);
    assert(values.every(Number.isInteger), `${key}: ${JSON.stringify(interval)}`);
    assert.equal(values.reduce((a, b) => a + b, 0), count, key);
  }
  for (const point of interval) {
    if (point.requests > 0) assert(point.average_latency_seconds > 0);
  }
}

test('native Express exporter through StatLite', async () => {
  const binary = process.env.STATLITE_BIN;
  assert(binary, 'Set STATLITE_BIN to the built StatLite executable');
  const app = express();
  app.set('env', 'test');
  app.use(bundle(configured ? {promClient: {collectDefaultMetrics: {}}} : {}));
  app.get('/ok', (_request, response) => response.send('ok'));
  app.get('/error', (_request, response) => response.sendStatus(500));
  app.get('/crash', () => { throw new Error('intentional unhandled route error'); });
  const server = app.listen(0, host);
  await once(server, 'listening');
  let directory, child, closed;
  try {
    directory = await mkdtemp(join(tmpdir(), 'statlite-express-'));
    const appURL = `http://${host}:${server.address().port}`;
    // Initialize all status tuples before the HTTP-only continuity baseline.
    await send(appURL, [['/ok', 200], ['/missing', 404], ['/error', 500]]);
    const config = join(directory, 'statlite.json');
    await writeFile(config, JSON.stringify({
      server: {listen: `${host}:${port}`},
      storage: {sqlite_path: join(directory, 'statlite.sqlite')},
      polling: {interval: '1s', timeout: '1s'},
      targets: [{name: 'express', type: 'express', url: appURL + '/metrics'}],
    }));
    child = spawn(binary, ['--config', config], {stdio: 'inherit'});
    closed = once(child, 'close');
    const first = await waitForPoll(child, 3);
    await send(appURL, [['/metrics', 200], ['/metrics', 200], ['/metrics', 200]]);
    const idle = await waitForPoll(child, 3, first.poll_id);
    await verifySeries(first.poll_id, idle.poll_id, {requests: 0, http_404: 0, http_4xx: 0, http_5xx: 0});

    await send(appURL, [['/ok', 200], ['/missing', 404], ['/crash', 500]]);
    const errors = await waitForPoll(child, 6, idle.poll_id);
    await verifySeries(idle.poll_id, errors.poll_id, {requests: 3, http_404: 1, http_4xx: 1, http_5xx: 1});

    await send(appURL, [...Array.from({length: 8}, () => ['/ok', 200]), ['/error', 500], ['/crash', 500]]);
    const mixed = await waitForPoll(child, 16, errors.poll_id);
    await verifySeries(errors.poll_id, mixed.poll_id, {requests: 10, http_404: 0, http_4xx: 0, http_5xx: 2});
    assert.equal(mixed.result.health_status, undefined);
    assert.equal(Boolean(mixed.result.process_start_time), configured);
    const samples = new Map(mixed.result.samples.map(sample => [sample.key, sample]));
    assert.equal(samples.get('process_cpu_usage')?.unit, configured ? 'cores' : undefined);
    assert.equal(samples.get('runtime_heap_used_bytes')?.unit, configured ? 'bytes' : undefined);
    if (configured) assert(samples.get('runtime_heap_used_bytes').value > 0);
  } finally {
    try {
      if (child) {
        child.kill();
        const forceKill = setTimeout(() => child.kill('SIGKILL'), 5000);
        try {
          await closed;
        } finally {
          clearTimeout(forceKill);
        }
      }
    } finally {
      await new Promise((resolve, reject) => server.close(error => error ? reject(error) : resolve()));
      if (directory) await rm(directory, {recursive: true, force: true});
    }
  }
});
