import type { ReactElement } from 'react'

import type { BudgetPark } from '../../../../state/budget/park.js'

/** The wait a parked run is in when this reader cannot answer it. */
export const Waiting = ({ park }: { readonly park: BudgetPark }): ReactElement | null =>
  park.answer === undefined ? (
    <p className="card-condition" data-waiting="budget">
      The run waits here for a person to raise the {park.envelope} limit, let this step finish or
      stop the run.
    </p>
  ) : null
