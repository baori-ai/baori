import { useCallback, useEffect, useRef, useState } from 'react'

import type { Api, RunPage } from '../../data/api.js'
import {
  addressWith,
  filtersOf,
  NO_FILTERS,
  queryOf,
  searching,
  type CodeCount,
  type FoundRun,
  type RunFilters,
} from '../../state/search/run-search.js'

/** What a search holds: the runs found so far, the next page's cursor, and how its last call went. */
export interface SearchHeld {
  readonly found?: readonly FoundRun[] | undefined
  readonly next: string
  readonly filling: boolean
  readonly busy: boolean
  readonly problem?: string | undefined
  readonly cursor: string
}

export interface RunSearchState extends SearchHeld {
  readonly filters: RunFilters
  readonly codes: readonly CodeCount[] | undefined
  readonly setFilters: (filters: RunFilters) => void
  readonly clear: () => void
  readonly more: () => void
  readonly retry: () => void
}

const EMPTY: SearchHeld = { next: '', filling: false, busy: false, cursor: '' }

const keepInAddress = (filters: RunFilters): void => {
  const { pathname, search, hash } = window.location
  const address = `${pathname}${addressWith(search, filters)}${hash}`
  if (address !== `${pathname}${search}${hash}`) window.history.replaceState(null, '', address)
}

const problemOf = (error: unknown): string =>
  `The search could not be loaded: ${error instanceof Error ? error.message : String(error)}`

const useCodes = (api: Api, asked: number): readonly CodeCount[] | undefined => {
  const [codes, setCodes] = useState<readonly CodeCount[] | undefined>()
  useEffect(() => {
    void api.codes().then(
      (found) => {
        setCodes(Array.isArray(found) ? found : [])
      },
      () => {
        setCodes([])
      },
    )
  }, [api, asked])
  return codes
}

type Change = (change: (was: SearchHeld) => SearchHeld) => void

const pageOf =
  (cursor: string, page: RunPage) =>
  (was: SearchHeld): SearchHeld => ({
    found: cursor === '' ? page.runs : [...(was.found ?? []), ...page.runs],
    next: page.next ?? '',
    filling: page.filling === true,
    busy: false,
    cursor,
  })

const refusedWith =
  (error: unknown) =>
  (was: SearchHeld): SearchHeld => ({ ...was, busy: false, problem: problemOf(error) })

const useLoad = (api: Api, filters: RunFilters, setHeld: Change): ((cursor: string) => void) => {
  const ticket = useRef(0)
  return useCallback(
    (cursor: string) => {
      const mine = ++ticket.current
      setHeld((was) => ({ ...was, busy: true, problem: undefined, cursor }))
      const kept: Change = (change) => {
        if (mine === ticket.current) setHeld(change)
      }
      void api.search(queryOf(filters, cursor)).then(
        (page) => {
          kept(pageOf(cursor, page))
        },
        (error: unknown) => {
          kept(refusedWith(error))
        },
      )
    },
    [api, filters, setHeld],
  )
}

/** The run search of the rail: its filters kept in the page address, its pages and the codes seen. */
export function useRunSearch(api: Api): RunSearchState {
  const [filters, setFilters] = useState(() => filtersOf(window.location.search))
  const [held, setHeld] = useState<SearchHeld>(EMPTY)
  const [asked, setAsked] = useState(0)
  const codes = useCodes(api, asked)
  const load = useLoad(api, filters, setHeld)
  useEffect(() => {
    keepInAddress(filters)
    if (searching(filters)) load('')
  }, [filters, load])
  const shown = searching(filters) ? held : EMPTY
  return {
    ...shown,
    filters,
    codes,
    setFilters,
    clear: () => {
      setFilters(NO_FILTERS)
    },
    more: () => {
      if (held.next !== '') load(held.next)
    },
    retry: () => {
      setAsked((count) => count + 1)
      load(held.cursor)
    },
  }
}
