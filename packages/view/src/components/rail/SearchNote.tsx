/** @jsxRuntime automatic */
/** @jsxImportSource react */
import type { ReactElement } from 'react'

import { filterWords, foundWords } from '../../state/search/run-search.js'
import type { RunSearchState } from './use-run-search.js'

/** What a search says beside its rows: how many it found, that it found none, its refusal and an older fill. */
export const SearchNote = ({ search }: { readonly search: RunSearchState }): ReactElement => {
  const found = search.found
  const none = found?.length === 0 && !search.busy
  return (
    <div className="search-note">
      {found === undefined && !search.busy ? null : (
        <p className="search-said" role="status" aria-live="polite">
          {found === undefined || search.busy ? '' : foundWords(found.length, search.next !== '')}
        </p>
      )}
      {none ? (
        <p className="search-none">
          No runs match {filterWords(search.filters)}.{' '}
          <button type="button" className="search-clear" onClick={search.clear}>
            Clear filters
          </button>
        </p>
      ) : null}
      {search.problem === undefined ? null : (
        <p className="search-problem" role="alert">
          {search.problem}{' '}
          <button type="button" className="search-clear" onClick={search.retry}>
            Try again
          </button>
        </p>
      )}
      {search.filling ? (
        <p className="search-filling">
          Older runs are still being filled in, so this search may not show them yet.
        </p>
      ) : null}
    </div>
  )
}
