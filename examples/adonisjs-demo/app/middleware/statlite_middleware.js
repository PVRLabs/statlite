export const metricsPath = '/statlite/metrics'

const startedAt = new Date(Date.now() - process.uptime() * 1000).toISOString()
const totals = {
  requests_total: 0,
  responses_404_total: 0,
  responses_4xx_total: 0,
  responses_5xx_total: 0,
  request_duration_seconds_total: 0,
}

let previousCpu = process.cpuUsage()
let previousTime = performance.now()
let cpuCores

export function snapshot() {
  const now = performance.now()
  const elapsedMillis = now - previousTime
  if (elapsedMillis >= 1000) {
    const cpu = process.cpuUsage()
    const usedMicros = cpu.user - previousCpu.user + cpu.system - previousCpu.system
    cpuCores = usedMicros / (elapsedMillis * 1000)
    previousCpu = cpu
    previousTime = now
  }

  return {
    schema: 'statlite-metrics/v1',
    integration: 'adonisjs',
    status: 'UP',
    started_at: startedAt,
    metrics: {
      ...totals,
      ...(cpuCores === undefined ? {} : { process_cpu_usage: cpuCores }),
      runtime_heap_used_bytes: process.memoryUsage().heapUsed,
      uptime_seconds: process.uptime(),
    },
  }
}

export default class StatLiteMiddleware {
  /**
   * @param {import('@adonisjs/core/http').HttpContext} ctx
   * @param {() => Promise<unknown>} next
   */
  async handle(ctx, next) {
    if (ctx.request.url(false) === metricsPath) {
      return next()
    }

    const started = performance.now()
    const outgoing = ctx.response.response
    outgoing.once('finish', () => {
      // AdonisJS can match a trailing slash to the same route.
      if (ctx.route?.pattern === metricsPath) return

      const status = outgoing.statusCode
      totals.requests_total++
      if (status === 404) totals.responses_404_total++
      if (status >= 400 && status < 500) totals.responses_4xx_total++
      if (status >= 500 && status < 600) totals.responses_5xx_total++
      totals.request_duration_seconds_total += (performance.now() - started) / 1000
    })
    return next()
  }
}
