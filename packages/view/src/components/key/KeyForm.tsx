import { useState, type ReactElement } from 'react'

import { UseKeyButton } from './UseKeyButton.js'

export interface KeyFormProps {
  readonly sentence: string | undefined
  /** Tries the key on the guard; the form stays up, with the key typed, until the guard takes it. */
  readonly onGive: (key: string) => Promise<void>
}

/**
 * Asks once for a key when the guard refuses the one the page holds. It submits through the form action prop
 * (RL-d29d); the key is controlled state, so the reset after the action leaves the typed key in place for a retry.
 */
export const KeyForm = ({ sentence, onGive }: KeyFormProps): ReactElement => {
  const [key, setKey] = useState('')
  return (
    <form
      className="key-form"
      aria-label="Key for this guard"
      action={async () => {
        if (key.trim() !== '') await onGive(key)
      }}
    >
      <p role="alert">{sentence ?? 'This guard needs a key.'}</p>
      <label>
        Key
        <input
          type="password"
          name="key"
          autoComplete="off"
          value={key}
          onChange={(event) => {
            setKey(event.target.value)
          }}
        />
      </label>
      <UseKeyButton className="action" />
    </form>
  )
}
