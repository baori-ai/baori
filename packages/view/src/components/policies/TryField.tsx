import type { ReactElement } from 'react'

import { NOT_A_NUMBER, type TryIt } from '../../state/policies/try-it.js'

export interface TryFieldProps {
  readonly id: string
  readonly box: TryIt
  readonly text: string
  readonly value: number | undefined
  readonly onText: (text: string) => void
}

/** The value to try, typed or slid; a value that is not a number says how to write one. */
export const TryField = ({ id, box, text, value, onText }: TryFieldProps): ReactElement => (
  <>
    <label htmlFor={`${id}-value`}>{box.read}</label>
    <input
      id={`${id}-value`}
      className="try-value"
      type="text"
      inputMode="decimal"
      value={text}
      aria-invalid={value === undefined}
      aria-describedby={value === undefined ? `${id}-hint` : undefined}
      onChange={(event) => {
        onText(event.target.value)
      }}
    />
    {value === undefined ? (
      <p id={`${id}-hint`} className="try-hint">
        {NOT_A_NUMBER}
      </p>
    ) : null}
    <input
      type="range"
      aria-label={`Slide ${box.read}`}
      min={box.min}
      max={box.max}
      value={value ?? box.start}
      onChange={(event) => {
        onText(event.target.value)
      }}
    />
  </>
)
