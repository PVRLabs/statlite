import { ServerResponse } from 'node:http'
import { performance } from 'node:perf_hooks'
import { endpoint, recordResponse } from '../utils/statlite-metrics'

export default defineNitroPlugin((app) => {
  app.hooks.hook('request', (event) => {
    const { req, res } = event.node
    // Nitro local dispatch uses a synthetic response. A real loopback HTTP
    // request uses a Node ServerResponse and belongs to the HTTP population.
    if (!(res instanceof ServerResponse) || req.url?.split('?', 1)[0] === endpoint) return
    const started = performance.now()
    res.once('finish', () => recordResponse(res.statusCode, started))
  })
})
