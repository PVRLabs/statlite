import { setTimeout as delay } from 'node:timers/promises'
import router from '@adonisjs/core/services/router'
import { metricsPath, snapshot } from '#middleware/statlite_middleware'

router.get(metricsPath, ({ response }) => {
  return response.header('Cache-Control', 'no-store').json(snapshot())
})

router.get('/', () => 'AdonisJS StatLite Metrics demo')
router.get('/case/ok', () => 'ok')
router.get('/case/slow', async () => {
  await delay(1250)
  return 'ok'
})
router.get('/case/not-found', ({ response }) => response.status(404).send('missing'))
router.get('/case/bad', ({ response }) => response.status(400).send('bad request'))
router.get('/case/error', ({ response }) => response.status(500).send('server error'))
router.get('/case/crash', () => { throw new Error('Intentional demo exception') })
