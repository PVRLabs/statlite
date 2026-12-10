import assert from 'node:assert/strict'
import { channel } from 'node:diagnostics_channel'
import { test } from 'node:test'
import { install, snapshot } from './metrics.js'

test('unexpected HTTP diagnostics payloads leave metrics and the process intact', () => {
  install()
  install()
  const start = channel('http.server.request.start')
  const finish = channel('http.server.response.finish')
  const before = snapshot().metrics

  start.publish(undefined)
  finish.publish(null)
  start.publish({ request: {}, response: {} })
  start.publish({ request: { url: '/' }, response: 1 })
  start.publish({
    get request() { throw new Error('Unexpected request accessor') },
  })

  const invalid = { statusCode: '500' }
  start.publish({ request: { url: '/' }, response: invalid })
  finish.publish({ response: invalid })

  const inaccessible = {
    get statusCode() { throw new Error('Unexpected response accessor') },
  }
  start.publish({ request: { url: '/' }, response: inaccessible })
  finish.publish({ response: inaccessible })
  finish.publish({
    get response() { throw new Error('Unexpected response accessor') },
  })

  const scrape = { statusCode: 200 }
  start.publish({ request: { url: '/statlite/metrics?poll=1' }, response: scrape })
  finish.publish({ response: scrape })
  for (const [key, value] of Object.entries(before)) {
    if (key.endsWith('_total')) assert.equal(snapshot().metrics[key], value)
  }

  const response = { statusCode: 404 }
  start.publish({ request: { url: '/missing' }, response })
  start.publish({ request: { url: '/missing' }, response })
  finish.publish({ response })
  finish.publish({ response })

  const after = snapshot().metrics
  assert.equal(after.requests_total, 1)
  assert.equal(after.responses_404_total, 1)
  assert.equal(after.responses_4xx_total, 1)
  assert.equal(after.responses_5xx_total, 0)
  assert.ok(after.request_duration_seconds_total > 0)
})
