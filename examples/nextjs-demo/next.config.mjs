export default {
  ...(process.env.STANDALONE === '1' ? { output: 'standalone' } : {}),
  async redirects() {
    return [{ source: '/moved', destination: '/', permanent: true }]
  },
}
