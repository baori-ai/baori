import type { ReactElement } from 'react'

import {
  meaningCostWords,
  searchWords,
  shapedWords,
  syncWords,
} from '../../../state/notebook/notebook-words.js'
import type { ShelfSearch, ShelfSync } from '../../../state/notebook/reduce-memory.js'
import { ShelfPassages } from './ShelfPassages.js'

export interface BookshelfProps {
  readonly searches: readonly ShelfSearch[]
  readonly synced: readonly ShelfSync[]
}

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
          <ShelfPassages passages={search.passages} />
          {search.cost === undefined ? null : (
            <p className="shelf-meta shelf-cost">{meaningCostWords(search)}</p>
          )}
          {search.shaped === undefined ? null : (
            <p className="shelf-meta shelf-shaped">{shapedWords(search.shaped)}</p>
          )}
        </li>
      ))}
    </ol>
  </section>
)
