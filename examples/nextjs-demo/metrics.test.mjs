import assert from 'node:assert/strict'
import { channel } from 'node:diagnostics_channel'
import { once } from 'node:events'
import { createServer } from 'node:http'
import { test } from 'node:test'
import { install, snapshot } from './metrics.js'

test('subscriber faults leave real HTTP responses and subsequent scrapes intact', async (t) => {
  const start = channel('http.server.request.start')
  const finish = channel('http.server.response.finish')
  let startFaults = 0
  let finishFaults = 0
  let failedResponse

  const injectStartFault = (event) => {
    if (event.request.url !== '/start-fault') return
    Object.defineProperty(event, 'request', {
      get() {
        startFaults++
        throw new Error('Injected start accounting fault')
      },
    })
  }
  const injectFinishFault = ({ request, response }) => {
    if (request?.url !== '/finish-fault') return
    failedResponse = response
    const statusCode = response.statusCode
    Object.defineProperty(response, 'statusCode', {
      configurable: true,
      get() {
        Object.defineProperty(response, 'statusCode', {
          configurable: true, enumerable: true, writable: true, value: statusCode,
        })
        finishFaults++
        throw new Error('Injected finish accounting fault')
      },
    })
  }
  // Register injectors first so the real HTTP events reach accounting with the fault armed.
  start.subscribe(injectStartFault)
  finish.subscribe(injectFinishFault)
  t.after(() => {
    start.unsubscribe(injectStartFault)
    finish.unsubscribe(injectFinishFault)
  })
  install()

  const server = createServer((request, response) => {
    if (request.url === '/statlite/metrics') {
      response.end(JSON.stringify(snapshot().metrics))
      return
    }
    response.writeHead(202).end('application response')
  })
  server.listen(0, '127.0.0.1')
  t.after(() => new Promise((resolve) => server.close(resolve)))
  await once(server, 'listening')
  const url = 'http://127.0.0.1:' + server.address().port

  for (const path of ['/start-fault', '/finish-fault']) {
    const response = await fetch(url + path)
    assert.equal(response.status, 202)
    assert.equal(await response.text(), 'application response')
  }
  assert.equal(startFaults, 1)
  assert.equal(finishFaults, 1)
  // Retain the failed response in the test and replay its finish to check that state was removed.
  finish.publish({ response: failedResponse })
  const dropped = await (await fetch(url + '/statlite/metrics')).json()
  assert.equal(dropped.requests_total, 0)
  assert.equal(dropped.request_duration_seconds_total, 0)

  const response = await fetch(url + '/healthy')
  assert.equal(response.status, 202)
  assert.equal(await response.text(), 'application response')
  const recovered = await (await fetch(url + '/statlite/metrics')).json()
  assert.equal(recovered.requests_total, 1)
  assert.ok(recovered.request_duration_seconds_total > 0)
})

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
  assert.equal(after.requests_total, before.requests_total + 1)
  assert.equal(after.responses_404_total, 1)
  assert.equal(after.responses_4xx_total, 1)
  assert.equal(after.responses_5xx_total, 0)
  assert.ok(after.request_duration_seconds_total > before.request_duration_seconds_total)
})
