import type { ReactElement } from 'react'

import { landedWords, type BudgetAnswer, type BudgetPark } from '../../../../state/budget/park.js'

const wordOf = ({ stopped, finish }: BudgetAnswer): string =>
  stopped ? 'stopped' : finish === undefined ? 'raised' : 'finishing'

/** What a budget answer did once it landed: the limit raised, the step let finish or the run stopped. */
export const Landed = ({ park }: { readonly park: BudgetPark }): ReactElement | null =>
  park.answer === undefined ? null : (
    <p className="said" role="status" data-landed={wordOf(park.answer)}>
      {landedWords(park, park.answer)}
    </p>
  )
