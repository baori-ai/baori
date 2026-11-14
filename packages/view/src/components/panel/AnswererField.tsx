import type { ReactElement } from 'react'

const FIELD = 'answer-by'
const PROBLEM = 'answer-by-problem'

export interface AnswererFieldProps {
  readonly value: string
  readonly problem: string | undefined
  readonly onChange: (value: string) => void
}

/** Asks once for the person's name as approvers.json has it; the page keeps it for the next card. */
export const AnswererField = ({ value, problem, onChange }: AnswererFieldProps): ReactElement => (
  <div className="field">
    <label htmlFor={FIELD}>Your name in approvers.json</label>
    <input
      id={FIELD}
      type="text"
      autoComplete="username"
      value={value}
      aria-invalid={problem === undefined ? undefined : true}
      aria-describedby={problem === undefined ? undefined : PROBLEM}
      onChange={(event) => {
        onChange(event.target.value)
      }}
    />
    {problem === undefined ? null : (
      <p className="field-problem" id={PROBLEM} role="alert" data-problem="yes">
        {problem}
      </p>
    )}
  </div>
)
