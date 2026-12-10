export async function register() {
  if (process.env.NEXT_RUNTIME === 'nodejs' && process.env.METRICS === '1') {
    const { install } = await import('./metrics.js')
    install()
  }
}
