export const dynamic = 'force-dynamic'

export default async function Page({ searchParams }) {
  if ((await searchParams).fail) throw new Error('Fixture SSR failure')
  return <main>Rendered at {Date.now()}</main>
}
