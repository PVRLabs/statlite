import { createHash } from 'node:crypto'

export default defineEventHandler(async (event) => {
  switch (getQuery(event).kind) {
    case '404': setResponseStatus(event, 404); break
    case '422': setResponseStatus(event, 422); break
    case '500': setResponseStatus(event, 500); break
    case 'throw': throw new Error('controlled error')
    case 'redirect': return sendRedirect(event, '/', 302)
    case 'slow': await new Promise(resolve => setTimeout(resolve, 180)); break
    case 'cpu': {
      const deadline = performance.now() + 180
      while (performance.now() < deadline) createHash('sha256').update('spike').digest()
      break
    }
  }
  return { ok: true }
})
