import { useState, type ReactElement } from 'react'

import {
  landedWords,
  raiseProblem,
  reachedWords,
  type BudgetPark,
} from '../../../state/budget/park.js'

export interface BudgetCardProps {
  readonly park: BudgetPark
  readonly live: boolean
  readonly refused?: string | undefined
  readonly settling?: boolean | undefined
  readonly typed?: string
  readonly tried?: boolean
  readonly onRaise: (limit: number) => void
  readonly onStop: () => void
}

const FIELD = 'budget-raise'
const PROBLEM = 'budget-raise-problem'

const Landed = ({ park }: { readonly park: BudgetPark }): ReactElement | null =>
  park.answer === undefined ? null : (
    <p className="said" role="status" data-landed={park.answer.stopped ? 'stopped' : 'raised'}>
      {landedWords(park, park.answer)}
    </p>
  )

const Waiting = ({ park }: { readonly park: BudgetPark }): ReactElement | null =>
  park.answer === undefined ? (
    <p className="card-condition" data-waiting="budget">
      The run waits here for a person to raise the {park.envelope} limit or stop the run.
    </p>
  ) : null

const LimitField = ({
  park,
  typed,
  problem,
  onType,
}: {
  readonly park: BudgetPark
  readonly typed: string
  readonly problem: string | undefined
  readonly onType: (value: string) => void
}): ReactElement => (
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

const RaiseForm = (props: BudgetCardProps): ReactElement => {
  const { park, settling } = props
  const [typed, setTyped] = useState(props.typed ?? '')
  const [tried, setTried] = useState(props.tried ?? false)
  const problem = tried ? raiseProblem(typed, park) : undefined
  return (
    <>
      <LimitField park={park} typed={typed} problem={problem} onType={setTyped} />
      <div className="card-buttons">
        <button
          type="button"
          className="approve"
          data-budget="raise"
          disabled={settling}
          onClick={() => {
            setTried(true)
            if (raiseProblem(typed, park) === undefined) props.onRaise(Number(typed.trim()))
          }}
        >
          Raise the limit
        </button>
        <button
          type="button"
          className="decline"
          data-budget="stop"
          disabled={settling}
          onClick={props.onStop}
        >
          Stop the run
        </button>
      </div>
      {props.refused === undefined ? null : (
        <p className="said" data-refused="yes">
          {props.refused}
        </p>
      )}
    </>
  )
}

/** A run parked at its budget: what was reached, a field for a new limit, and Raise or Stop. */
export const BudgetCard = (props: BudgetCardProps): ReactElement => {
  const { park, live } = props
  return (
    <section className="card" data-card="budget" aria-label="A run at its budget">
      <h2 className="card-title">Budget reached</h2>
      <p className="said">{reachedWords(park)}</p>
      {live && park.answer === undefined ? <RaiseForm {...props} /> : <Waiting park={park} />}
      <Landed park={park} />
    </section>
  )
}
