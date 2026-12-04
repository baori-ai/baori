/** @jsxRuntime automatic */
/** @jsxImportSource react */
import type { ReactElement } from 'react'

import { runsWord, withFilter } from '../../state/search/run-search.js'
import type { RunSearchState } from './use-run-search.js'

/** The error-code picker: always open, each code with its run count and catalog description, applied on pick. */
export const ErrorCodes = ({ search }: { readonly search: RunSearchState }): ReactElement => {
  const codes = search.codes ?? []
  return (
    <fieldset className="search-filter search-codes">
      <legend>Error code</legend>
      {codes.length === 0 ? (
        <button type="button" className="search-code" disabled>
          {search.codes === undefined ? 'Loading error codes' : 'No error codes yet'}
        </button>
      ) : (
        codes.map((code) => {
          const picked = search.filters.code === code.code
          return (
            <button
              key={code.code}
              type="button"
              className="search-code"
              aria-pressed={picked}
              data-code={code.code}
              onClick={() => {
                search.setFilters(withFilter(search.filters, 'code', picked ? '' : code.code))
              }}
            >
              <span className="search-code-line">
                <span className="mono">{code.code}</span>
                <span>{runsWord(code.runs)}</span>
              </span>
              <span className="search-code-words">{code.description}</span>
            </button>
          )
        })
      )}
    </fieldset>
  )
}
