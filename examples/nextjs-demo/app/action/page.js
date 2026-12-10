import { redirect } from 'next/navigation'

export default function Page() {
  async function submit() {
    'use server'
    redirect('/ssr')
  }
  return <form action={submit}><button>Submit</button></form>
}
