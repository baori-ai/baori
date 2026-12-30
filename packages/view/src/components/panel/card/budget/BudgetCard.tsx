import type { ReactElement } from 'react'

import { amountWords, reachedWords, type BudgetPark } from '../../../../state/budget/park.js'
import { Landed } from './Landed.js'
import { RaiseForm } from './RaiseForm.js'
import { Waiting } from './Waiting.js'

export interface BudgetCardProps {
  readonly park: BudgetPark
  readonly live: boolean
  readonly refused?: string | undefined
  readonly settling?: boolean | undefined
  readonly typed?: string
  readonly tried?: boolean
  readonly onRaise: (limit: number) => void
  readonly onFinish: () => void
  readonly onStop: () => void
}

/** A run parked at its budget: what was reached, what is left to spend, a field for a new limit, and Raise, Finish or Stop. */
export const BudgetCard = (props: BudgetCardProps): ReactElement => {
  const { park, live } = props
  return (
    <section className="card" data-card="budget" aria-label="A run at its budget">
      <h2 className="card-title">Budget reached</h2>
      <p className="said">{reachedWords(park)}</p>
      {park.most === undefined ? null : (
        <p className="said" data-most="yes">
          This agent allows at most {amountWords(park, park.most)}.
        </p>
      )}
      {park.estimate === undefined ? null : (
        <p className="said" data-estimate="yes">
          {park.estimate}
        </p>
      )}
      {live && park.answer === undefined ? (
        <RaiseForm
          park={park}
          refused={props.refused}
          settling={props.settling}
          typed={props.typed}
          tried={props.tried}
          onRaise={props.onRaise}
          onFinish={props.onFinish}
          onStop={props.onStop}
        />
      ) : (
        <Waiting park={park} />
      )}
      <Landed park={park} />
    </section>
  )
}
