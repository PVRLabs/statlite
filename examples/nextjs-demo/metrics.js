import { subscribe } from 'node:diagnostics_channel'

const key = Symbol.for('statlite.nextjs.metrics.v1')
const metricsPath = '/statlite/metrics'

function subscribeSafely(channel, observe) {
  subscribe(channel, (event) => {
    try {
      observe(event)
    } catch {
      // Experimental payloads may change. Drop the observation without throwing into Node.
    }
  })
}

export function install() {
  if (globalThis[key]) return

  const startedAt = new Date(performance.timeOrigin).toISOString()
  const starts = new WeakMap()
  const totals = {
    requests_total: 0,
    responses_404_total: 0,
    responses_4xx_total: 0,
    responses_5xx_total: 0,
    request_duration_seconds_total: 0,
  }
  let lastCPU = process.cpuUsage()
  let lastTime = performance.now()
  let cores

  globalThis[key] = () => {
    const now = performance.now()
    const elapsed = now - lastTime
    if (elapsed >= 1000) {
      const cpu = process.cpuUsage()
      cores = (cpu.user + cpu.system - lastCPU.user - lastCPU.system) / (elapsed * 1000)
      lastCPU = cpu
      lastTime = now
    }
    return {
      schema: 'statlite-metrics/v1',
      integration: 'nextjs',
      status: 'UP',
      started_at: startedAt,
      metrics: {
        ...totals,
        ...(cores === undefined ? {} : { process_cpu_usage: cores }),
        runtime_heap_used_bytes: process.memoryUsage().heapUsed,
        uptime_seconds: process.uptime(),
      },
    }
  }

  subscribeSafely('http.server.request.start', (event) => {
    const url = event?.request?.url
    const response = event?.response
    if (typeof url !== 'string' || !response || typeof response !== 'object') return
    if (url === metricsPath || url.startsWith(metricsPath + '?') || starts.has(response)) return
    starts.set(response, performance.now())
  })
  subscribeSafely('http.server.response.finish', (event) => {
    const response = event?.response
    const start = starts.get(response)
    if (start === undefined) return
    starts.delete(response)
    const status = response.statusCode
    if (!Number.isInteger(status) || status < 100 || status > 999) return
    const duration = (performance.now() - start) / 1000
    if (!Number.isFinite(duration) || duration < 0) return
    totals.requests_total++
    if (status === 404) totals.responses_404_total++
    if (status >= 400 && status < 500) totals.responses_4xx_total++
    if (status >= 500 && status < 600) totals.responses_5xx_total++
    totals.request_duration_seconds_total += duration
  })
}

export function snapshot() {
  return globalThis[key]?.()
}
