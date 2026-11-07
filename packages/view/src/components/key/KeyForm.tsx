import { useState, type ReactElement } from 'react'

export interface KeyFormProps {
  readonly sentence: string | undefined
  readonly onGive: (key: string) => void
}

/** Asks once for a key when the guard refuses the one the page holds. */
export const KeyForm = ({ sentence, onGive }: KeyFormProps): ReactElement => {
  const [key, setKey] = useState('')
  return (
    <form
      className="key-form"
      aria-label="Key for this guard"
      onSubmit={(event) => {
        event.preventDefault()
        if (key.trim() !== '') onGive(key)
      }}
    >
      <p role="alert">{sentence ?? 'This guard needs a key.'}</p>
      <label>
        Key
        <input
          type="password"
          autoComplete="off"
          value={key}
          onChange={(event) => {
            setKey(event.target.value)
          }}
        />
      </label>
      <button type="submit">Use this key</button>
    </form>
  )
}
