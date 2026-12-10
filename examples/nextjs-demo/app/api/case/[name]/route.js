import { setTimeout as delay } from 'node:timers/promises'

export const dynamic = 'force-dynamic'

export async function GET(_request, { params }) {
  const { name } = await params
  switch (name) {
    case 'missing': return new Response('Explicit missing', { status: 404 })
    case 'bad': return new Response('Invalid request', { status: 400 })
    case 'failed': return new Response('Unavailable', { status: 503 })
    case 'throw': throw new Error('Fixture route failure')
    case 'slow': await delay(180); break
    case 'stream':
      return new Response(new ReadableStream({
        async start(controller) {
          controller.enqueue(new TextEncoder().encode('start\n'))
          await delay(180)
          controller.enqueue(new TextEncoder().encode('end\n'))
          controller.close()
        },
      }))
  }
  return new Response('OK')
}
