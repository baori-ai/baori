import type { ReactElement } from 'react'

import type { ShelfPassage } from '../../../state/notebook/reduce-memory.js'

/** The passages one search used, each with its source, or a line saying none was found. */
export const ShelfPassages = ({
  passages,
}: {
  readonly passages: readonly ShelfPassage[]
}): ReactElement =>
  passages.length === 0 ? (
    <p className="shelf-none">No passage found</p>
  ) : (
    <ul className="shelf-passages">
      {passages.map((passage) => (
        <li key={passage.id} className="shelf-passage">
          <span className="shelf-name">{passage.id}</span>
          <span className="shelf-source">from {passage.source ?? 'its set'}</span>
          {passage.dataClass === undefined ? null : (
            <span className={`chip chip-${passage.dataClass}`}>{passage.dataClass}</span>
          )}
        </li>
      ))}
    </ul>
  )
