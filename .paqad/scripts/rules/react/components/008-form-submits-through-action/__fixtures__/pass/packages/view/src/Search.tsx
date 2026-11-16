import { useActionState } from 'react'

export function Search({ find }: { find: (words: string) => Promise<string> }) {
  const [found, act, pending] = useActionState(
    async (_last: string, data: FormData) => find(String(data.get('words'))),
    '',
  )
  // An onSubmit handler is not used here.
  return (
    <form action={act} title="onSubmit= is only text">
      <input name="words" disabled={pending} />
      <output>{found}</output>
    </form>
  )
}
