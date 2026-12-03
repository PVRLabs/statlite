import { performance } from 'node:perf_hooks'

export const endpoint = '/statlite/metrics'

const startedAt = new Date(Date.now() - process.uptime() * 1000).toISOString()
const totals = {
  requests_total: 0,
  responses_404_total: 0,
  responses_4xx_total: 0,
  responses_5xx_total: 0,
  request_duration_seconds_total: 0,
}
let previousCPU = process.cpuUsage()
let previousTime = performance.now()

export function recordResponse(status: number, started: number) {
  totals.requests_total++
  if (status === 404) totals.responses_404_total++
  if (status >= 400 && status < 500) totals.responses_4xx_total++
  if (status >= 500 && status < 600) totals.responses_5xx_total++
  totals.request_duration_seconds_total += (performance.now() - started) / 1000
}

export function snapshot() {
  const now = performance.now()
  const cpu = process.cpuUsage()
  const elapsed = now - previousTime
  const cores = elapsed > 0
    ? (cpu.user - previousCPU.user + cpu.system - previousCPU.system) / (elapsed * 1000)
    : undefined
  previousTime = now
  previousCPU = cpu

  return {
    schema: 'statlite-metrics/v1',
    integration: 'vue-nuxt',
    status: 'UP',
    started_at: startedAt,
    metrics: {
      ...totals,
      process_cpu_usage: cores,
      runtime_heap_used_bytes: process.memoryUsage().heapUsed,
      uptime_seconds: process.uptime(),
    },
  }
}
