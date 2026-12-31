import { useId, type ReactElement } from 'react'

import { amountWords, finishProblem, type BudgetPark } from '../../../../state/budget/park.js'

export interface BudgetButtonsProps {
  readonly park: BudgetPark
  readonly settling?: boolean | undefined
  readonly onRaise: () => void
  readonly onFinish: () => void
  readonly onStop: () => void
}

interface Choice {
  readonly word: 'raise' | 'finish' | 'stop'
  readonly label: string
  readonly does: string
  readonly press: () => void
  readonly problem?: string | undefined
}

const choicesOf = (props: BudgetButtonsProps): readonly Choice[] => {
  const { park } = props
  const upTo = park.most === undefined ? '' : `, up to ${amountWords(park, park.most)} in all`
  return [
    {
      word: 'raise',
      label: 'Raise the limit',
      does: 'The run goes on, up to the new limit.',
      press: props.onRaise,
    },
    {
      word: 'finish',
      label: 'Finish this step, then stop',
      does: `Only this step runs${upTo}. Then the run ends, and what it did so far is kept.`,
      press: props.onFinish,
      problem: finishProblem(park),
    },
    {
      word: 'stop',
      label: 'Stop the run',
      does: 'The run ends now, and this step does not run.',
      press: props.onStop,
    },
  ]
}

/** The three answers to a run at its budget, each with what it does, tied to its button wherever the card stands. */
export const BudgetButtons = (props: BudgetButtonsProps): ReactElement => {
  const id = useId()
  return (
    <div className="budget-choices">
      {choicesOf(props).map(({ word, label, does, press, problem }) => (
        <div key={word}>
          <button
            type="button"
            className={word === 'raise' ? 'approve' : 'decline'}
            data-budget={word}
            disabled={props.settling === true || problem !== undefined}
            aria-describedby={`${id}-${word}`}
            onClick={press}
          >
            {label}
          </button>
          <p id={`${id}-${word}`} className="card-condition">
            {does}
            {problem === undefined ? null : <strong data-finish-problem="yes"> {problem}</strong>}
          </p>
        </div>
      ))}
    </div>
  )
}
