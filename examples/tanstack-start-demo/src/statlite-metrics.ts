const startedAt = new Date(Date.now() - process.uptime() * 1000).toISOString()
const totals = {
  requests_total: 0,
  responses_404_total: 0,
  responses_4xx_total: 0,
  responses_5xx_total: 0,
  request_duration_seconds_total: 0,
}

let lastCpu = process.cpuUsage()
let lastTime = process.hrtime.bigint()
let cpuCores: number | undefined

export function record(status: number, seconds: number) {
  totals.requests_total++
  if (status === 404) totals.responses_404_total++
  if (status >= 400 && status < 500) totals.responses_4xx_total++
  if (status >= 500 && status < 600) totals.responses_5xx_total++
  totals.request_duration_seconds_total += seconds
}

export function snapshot() {
  const now = process.hrtime.bigint()
  const elapsedMicros = Number(now - lastTime) / 1_000
  if (elapsedMicros >= 1_000_000) {
    const cpu = process.cpuUsage()
    cpuCores = (cpu.user + cpu.system - lastCpu.user - lastCpu.system) / elapsedMicros
    lastCpu = cpu
    lastTime = now
  }

  return Response.json({
    schema: 'statlite-metrics/v1',
    integration: 'tanstack-start',
    status: 'UP',
    started_at: startedAt,
    metrics: {
      ...totals,
      ...(cpuCores === undefined ? {} : { process_cpu_usage: cpuCores }),
      runtime_heap_used_bytes: process.memoryUsage().heapUsed,
      uptime_seconds: process.uptime(),
    },
  }, { headers: { 'Cache-Control': 'no-store' } })
}
