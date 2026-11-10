import type { ReactElement } from 'react'

import { landedWords, type BudgetPark } from '../../../../state/budget/park.js'

/** What a budget answer did once it landed: the limit raised or the run stopped. */
export const Landed = ({ park }: { readonly park: BudgetPark }): ReactElement | null =>
  park.answer === undefined ? null : (
    <p className="said" role="status" data-landed={park.answer.stopped ? 'stopped' : 'raised'}>
      {landedWords(park, park.answer)}
    </p>
  )
