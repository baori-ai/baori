import type { Ref } from 'react'

// A ref is an ordinary prop; forwardRef is not needed.
export function Field({ label, ref }: { label: string; ref?: Ref<HTMLInputElement> }) {
  return <input ref={ref} aria-label={label} title="no forwardRef here" />
}
