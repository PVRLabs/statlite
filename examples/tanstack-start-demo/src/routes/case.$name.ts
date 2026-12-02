import { createFileRoute } from '@tanstack/react-router'
import { setTimeout } from 'node:timers/promises'

export const Route = createFileRoute('/case/$name')({
  server: {
    handlers: {
      GET: async ({ params }) => {
        switch (params.name) {
          case 'bad': return new Response('Bad request', { status: 400 })
          case 'not-found': return new Response('Missing item', { status: 404 })
          case 'error': return new Response('Explicit error', { status: 500 })
          case 'crash': throw new Error('Intentional demo failure')
          case 'slow': await setTimeout(150)
        }
        return new Response('OK')
      },
    },
  },
})
