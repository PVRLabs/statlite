import { Ignitor } from '@adonisjs/core'

const root = new URL('../', import.meta.url)
const importer = (file) => import(file.startsWith('.') ? new URL(file, root).href : file)

const ignitor = new Ignitor(root, { importer })
ignitor.tap((app) => {
  app.listen('SIGTERM', () => app.terminate())
  app.listen('SIGINT', () => app.terminate())
})

await ignitor.httpServer().start()
