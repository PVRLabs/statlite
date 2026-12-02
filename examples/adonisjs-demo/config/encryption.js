import { randomBytes } from 'node:crypto'
import { defineConfig, drivers } from '@adonisjs/core/encryption'

// This loopback demo uses no sessions and needs no persistent encryption key.
export default defineConfig({
  default: 'gcm',
  list: { gcm: drivers.aes256gcm({ id: 'gcm', keys: [randomBytes(32).toString('hex')] }) },
})
