import type { ReactElement } from 'react'

import { BaoFigure } from '../bao/BaoFigure.js'

/** Nothing waits for a person: Bao naps and one sentence says so. */
export const NeedsEmpty = (): ReactElement => (
  <div className="needs-empty" data-needs-empty="yes">
    <svg className="bao-still" viewBox="-30 -40 60 46" aria-hidden="true" focusable="false">
      <BaoFigure pose="nap" />
    </svg>
    <p>Nothing waits for you. Bao is napping; new questions show here.</p>
  </div>
)
