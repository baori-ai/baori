import type { ReactElement } from 'react'

import { landedWords, reachedWords, type BudgetPark } from '../../../../state/budget/park.js'
import { RaiseForm } from './RaiseForm.js'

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

/** A run parked at its budget: what was reached, a field for a new limit, and Raise or Stop. */
export const BudgetCard = (props: BudgetCardProps): ReactElement => {
  const { park, live } = props
  return (
    <section className="card" data-card="budget" aria-label="A run at its budget">
      <h2 className="card-title">Budget reached</h2>
      <p className="said">{reachedWords(park)}</p>
      {live && park.answer === undefined ? (
        <RaiseForm
          park={park}
          refused={props.refused}
          settling={props.settling}
          typed={props.typed}
          tried={props.tried}
          onRaise={props.onRaise}
          onStop={props.onStop}
        />
      ) : (
        <Waiting park={park} />
      )}
      <Landed park={park} />
    </section>
  )
}
