import { snapshot } from '../../../metrics'

export const dynamic = 'force-dynamic'

export function GET() {
  const data = snapshot()
  if (!data) return new Response('Metrics disabled', { status: 404 })
  return Response.json(data, { headers: { 'Cache-Control': 'no-store' } })
}
