export function Keys({ next }: { next: () => void }) {
  return (
    <div
      onKeyDown={(event) => {
        if (event.key === 'ArrowDown') {
          event.preventDefault()
          next()
        }
      }}
    />
  )
}
