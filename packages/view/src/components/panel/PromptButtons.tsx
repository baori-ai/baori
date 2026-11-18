import type { ReactElement } from 'react'

import { offersSignIn, type Phase } from '../../state/reconfirm/reconfirm.js'

interface ButtonsProps {
  readonly phase: Phase
  readonly onSignIn: () => void
  readonly onCancel: () => void
}

export const PromptButtons = ({ phase, onSignIn, onCancel }: ButtonsProps): ReactElement => (
  <div className="card-buttons">
    {offersSignIn(phase) ? (
      <button type="button" className="fresh" onClick={onSignIn}>
        Sign in again
      </button>
    ) : null}
    {phase === 'asked' || phase === 'expired' ? (
      <button type="button" className="fresh" onClick={onCancel}>
        Not now
      </button>
    ) : null}
  </div>
)
