import { snapshot } from '../../utils/statlite-metrics'

export default defineEventHandler((event) => {
  setResponseHeader(event, 'Cache-Control', 'no-store')
  return snapshot()
})
