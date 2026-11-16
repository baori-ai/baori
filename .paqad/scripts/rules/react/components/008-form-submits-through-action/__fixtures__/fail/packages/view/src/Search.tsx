export function Search({ find }: { find: (words: string) => void }) {
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        find(new FormData(event.currentTarget).get('words') as string)
      }}
    >
      <input name="words" />
    </form>
  )
}
