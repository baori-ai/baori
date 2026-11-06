import type { ReactElement } from 'react'

export interface ChangeFieldProps {
  readonly field: string
  readonly value: string
  readonly onChange: (value: string) => void
}

export const ChangeField = ({ field, value, onChange }: ChangeFieldProps): ReactElement => (
  <div className="field">
    <label htmlFor={`change-${field}`}>Change {field}</label>
    <input
      id={`change-${field}`}
      type="text"
      autoComplete="off"
      inputMode="decimal"
      value={value}
      onChange={(event) => {
        onChange(event.target.value)
      }}
    />
  </div>
)
