import { building } from '$app/environment'
import { base } from '$app/paths'
import { record, snapshot } from '$lib/server/statlite-metrics.js'

const metricsPath = base + '/statlite/metrics'

export async function metrics({ event, resolve }) {
  if (building || event.isSubRequest) return resolve(event)
  // Kit can rewrite event.url for data requests. Match the original Node request target too.
  if (event.url.pathname === metricsPath &&
      event.platform?.req?.url?.split('?', 1)[0] === metricsPath) {
    if (event.request.method === 'GET') return snapshot()
    return new Response(null, {
      status: 405,
      headers: { Allow: 'GET', 'Cache-Control': 'no-store' },
    })
  }

  const start = process.hrtime.bigint()
  const response = await resolve(event)
  record(response.status, Number(process.hrtime.bigint() - start) / 1e9)
  return response
}

export const handle = metrics
