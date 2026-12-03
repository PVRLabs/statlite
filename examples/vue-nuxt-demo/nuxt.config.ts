export default defineNuxtConfig({
  telemetry: false,
  vite: { ssr: { noExternal: ['unctx'] } },
  nitro: { preset: 'node-server' },
  routeRules: { '/cached': { cache: { maxAge: 60 } } },
})
