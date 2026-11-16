import { forwardRef } from 'react'

export const Field = forwardRef<HTMLInputElement, { label: string }>(function Field(props, ref) {
  return <input ref={ref} aria-label={props.label} />
})
