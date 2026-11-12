export const Focus = () => (
  <button
    type="button"
    ref={node => node?.focus()}
  >
    go
  </button>
)
