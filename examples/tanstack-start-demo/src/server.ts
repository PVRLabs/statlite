import start, { createServerEntry } from '@tanstack/react-start/server-entry'
import { record, snapshot } from './statlite-metrics'

export default createServerEntry({
  async fetch(request, options) {
    if (new URL(request.url).pathname === '/statlite/metrics') {
      if (request.method !== 'GET') {
        return new Response(null, { status: 405, headers: { Allow: 'GET' } })
      }
      return snapshot()
    }

    const started = performance.now()
    const response = await start.fetch(request, options)
    record(response.status, (performance.now() - started) / 1000)
    return response
  },
})
