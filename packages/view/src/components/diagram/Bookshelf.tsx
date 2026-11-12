import type { ReactElement } from 'react'

import { searchWords, syncWords } from '../../state/notebook/notebook-words.js'
import type { ShelfPassage, ShelfSearch, ShelfSync } from '../../state/notebook/reduce-memory.js'

export interface BookshelfProps {
  readonly searches: readonly ShelfSearch[]
  readonly synced: readonly ShelfSync[]
}

const Passages = ({ passages }: { readonly passages: readonly ShelfPassage[] }): ReactElement =>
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

/** The bookshelf beside the flow: each search and each passage it used with its source. */
export const Bookshelf = ({ searches, synced }: BookshelfProps): ReactElement => (
  <section className="shelf bookshelf" aria-label="Bookshelf">
    <h2 className="shelf-title">Bookshelf</h2>
    <ol className="shelf-lines">
      {synced.map((sync, index) => (
        <li key={`sync-${String(index)}`} className="shelf-line is-synced">
          <p className="shelf-meta">{syncWords(sync)}</p>
        </li>
      ))}
      {searches.map((search, index) => (
        <li
          key={`${search.path}-${String(index)}`}
          className="shelf-line is-search"
          data-step={search.path}
        >
          <p className="shelf-head">
            <span className="shelf-verb">{searchWords(search)}</span>
            <span className="shelf-untrusted">untrusted</span>
          </p>
          <Passages passages={search.passages} />
        </li>
      ))}
    </ol>
  </section>
)
