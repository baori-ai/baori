import type { ReactElement } from 'react'
import { useFormStatus } from 'react-dom'

import { Icon } from '../player/Icon.js'

export interface UseKeyButtonProps {
  /** The button's look where it stands; the Controls page gives it the page's button style. */
  readonly className?: string
}

/** The key form's submit button, held while the key is tried so a second press cannot send it twice. */
export const UseKeyButton = ({ className }: UseKeyButtonProps): ReactElement => {
  const { pending } = useFormStatus()
  return (
    <button type="submit" className={className} disabled={pending} aria-busy={pending}>
      <Icon name="key" className="nav-icon" />
      {pending ? 'Trying this key…' : 'Use this key'}
    </button>
  )
}
