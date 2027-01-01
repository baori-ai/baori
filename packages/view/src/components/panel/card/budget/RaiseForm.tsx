import { useState, type ReactElement } from 'react'

import { raiseProblem, type BudgetPark } from '../../../../state/budget/park.js'
import { BudgetButtons } from './BudgetButtons.js'
import { LimitField } from './LimitField.js'

export interface RaiseFormProps {
  readonly park: BudgetPark
  readonly refused?: string | undefined
  readonly settling?: boolean | undefined
  readonly typed?: string | undefined
  readonly tried?: boolean | undefined
  readonly onRaise: (limit: number) => void
  readonly onFinish: () => void
  readonly onStop: () => void
}

/** The new limit field with Raise the limit, Finish this step and Stop the run, and the refusal of an answer that did not land. */
export const RaiseForm = (props: RaiseFormProps): ReactElement => {
  const { park, settling } = props
  const [typed, setTyped] = useState(props.typed ?? '')
  const [tried, setTried] = useState(props.tried ?? false)
  const problem = tried ? raiseProblem(typed, park) : undefined
  return (
    <>
      <LimitField park={park} typed={typed} problem={problem} onType={setTyped} />
      <BudgetButtons
        park={park}
        settling={settling}
        onRaise={() => {
          setTried(true)
          if (raiseProblem(typed, park) === undefined) props.onRaise(Number(typed.trim()))
        }}
        onFinish={props.onFinish}
        onStop={props.onStop}
      />
      <div role="status">
        {props.refused === undefined ? null : (
          <p className="said" data-refused="yes">
            {props.refused}
          </p>
        )}
      </div>
    </>
  )
}
