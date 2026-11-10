import { useState, type ReactElement } from 'react'

import { raiseProblem, type BudgetPark } from '../../../../state/budget/park.js'
import { LimitField } from './LimitField.js'

export interface RaiseFormProps {
  readonly park: BudgetPark
  readonly refused?: string | undefined
  readonly settling?: boolean | undefined
  readonly typed?: string | undefined
  readonly tried?: boolean | undefined
  readonly onRaise: (limit: number) => void
  readonly onStop: () => void
}

/** The new limit field with Raise the limit and Stop the run, and the refusal of an answer that did not land. */
export const RaiseForm = (props: RaiseFormProps): ReactElement => {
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
