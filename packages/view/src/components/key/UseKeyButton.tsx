import type { ReactElement } from 'react'
import { useFormStatus } from 'react-dom'

/** The key form's submit button, held while the key is tried so a second press cannot send it twice. */
export const UseKeyButton = (): ReactElement => {
  const { pending } = useFormStatus()
  return (
    <button type="submit" disabled={pending} aria-busy={pending}>
      {pending ? 'Trying this key…' : 'Use this key'}
    </button>
  )
}
