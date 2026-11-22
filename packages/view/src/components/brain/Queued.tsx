import type { ReactElement } from 'react'

import type { Board } from '../../data/brain/board-api.js'
import { queuedWords } from '../../state/brain/board-state.js'
import { ToneLabel } from './ToneLabel.js'

/** The happenings still waiting for intake. */
export const Queued = ({ board }: { readonly board: Board }): ReactElement => (
  <section aria-labelledby="brain-queued" data-part="queued" className="brain-section">
    <h2 id="brain-queued" className="brain-subheading">
      Queued happenings
    </h2>
    <p data-queued={board.queued} className="brain-row">
      <ToneLabel
        tone={board.queued === 0 ? 'ok' : 'attention'}
        text={board.queued === 0 ? 'Filed' : 'Queued'}
      />
      <span>{queuedWords(board.queued)}</span>
    </p>
  </section>
)
