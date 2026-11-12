let held: HTMLElement | null = null

export const Keep = () => (
  <div ref={(node) => (held = node)}>
    kept
  </div>
)

export const read = () => held
