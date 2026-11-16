export function Note({ save }: { save: (event: { preventDefault(): void }) => void }) {
  return <form className="note" onSubmit={save}><textarea name="text" /></form>
}
