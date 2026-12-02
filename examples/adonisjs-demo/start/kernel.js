import server from '@adonisjs/core/services/server'

server.use([() => import('#middleware/statlite_middleware')])
