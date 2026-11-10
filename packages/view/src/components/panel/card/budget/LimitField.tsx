import type { ReactElement } from 'react'

import type { BudgetPark } from '../../../../state/budget/park.js'

const FIELD = 'budget-raise'
const PROBLEM = 'budget-raise-problem'

export interface LimitFieldProps {
  readonly park: BudgetPark
  readonly typed: string
  readonly problem: string | undefined
  readonly onType: (value: string) => void
}

/** The field for a new budget limit, with its problem under it once a raise was tried. */
export const LimitField = ({ park, typed, problem, onType }: LimitFieldProps): ReactElement => (
  <div className="field">
    <label htmlFor={FIELD}>
      New {park.envelope} {park.field} limit
    </label>
    <input
      id={FIELD}
      type="text"
      autoComplete="off"
      inputMode="decimal"
      value={typed}
      aria-invalid={problem === undefined ? undefined : true}
      aria-describedby={problem === undefined ? undefined : PROBLEM}
      onChange={(event) => {
        onType(event.target.value)
      }}
    />
    {problem === undefined ? null : (
      <p className="field-problem" id={PROBLEM} data-problem="yes">
        {problem}
      </p>
    )}
  </div>
)
