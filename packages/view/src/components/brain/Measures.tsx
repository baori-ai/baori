import type { ReactElement } from 'react'

import type { Board } from '../../data/brain/board-api.js'
import { groupRows, kindWords, kindsOf, looseKinds } from '../../state/brain/board-state.js'

/** The picture by group: each group's count and its kinds, then the kinds in no group. */
export const Measures = ({ board }: { readonly board: Board }): ReactElement => (
  <section aria-labelledby="brain-measures" data-part="measures" className="brain-section">
    <h2 id="brain-measures" className="brain-subheading">
      The picture by group
    </h2>
    <ul className="brain-grid">
      {groupRows(board).map(({ group, count }) => (
        <li key={group} data-group={group} className="brain-card">
          <span className="brain-figure">{count}</span>
          <span>{group}</span>
          {[...kindsOf(board, group)].map((kind) => (
            <span key={kind.kind} data-kind={kind.kind} className="brain-muted">
              {kindWords(kind)}
            </span>
          ))}
        </li>
      ))}
    </ul>
    {looseKinds(board).length === 0 ? null : (
      <p className="brain-muted">
        Kinds in no group:{' '}
        {looseKinds(board)
          .map(({ kind, count }) => `${kind} ${String(count)}`)
          .join(', ')}
      </p>
    )}
  </section>
)
