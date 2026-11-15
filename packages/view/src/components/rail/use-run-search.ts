import { useEffect, useState } from 'react'

import type { Api, RunPage } from '../../data/api.js'
import {
  addressWith,
  filtersOf,
  queryOf,
  searching,
  type CodeCount,
  type FoundRun,
  type RunFilters,
} from '../../state/search/run-search.js'

export interface RunSearchState {
  readonly filters: RunFilters
  readonly codes: readonly CodeCount[]
  readonly found: readonly FoundRun[] | undefined
  readonly next: string
  readonly setFilters: (filters: RunFilters) => void
  readonly more: () => void
}

const keepInAddress = (filters: RunFilters): void => {
  const { pathname, search, hash } = window.location
  const address = `${pathname}${addressWith(search, filters)}${hash}`
  if (address !== `${pathname}${search}${hash}`) window.history.replaceState(null, '', address)
}

/** The run search of the rail: its filters kept in the page address, its pages and the codes seen. */
export function useRunSearch(api: Api): RunSearchState {
  const [filters, setFilters] = useState(() => filtersOf(window.location.search))
  const [codes, setCodes] = useState<readonly CodeCount[]>([])
  const [page, setPage] = useState<RunPage | undefined>()
  const [found, setFound] = useState<readonly FoundRun[] | undefined>()
  useEffect(() => {
    void api.codes().then(
      (found) => {
        setCodes(Array.isArray(found) ? found : [])
      },
      () => undefined,
    )
  }, [api])
  useEffect(() => {
    keepInAddress(filters)
    if (!searching(filters)) return
    void api.search(queryOf(filters)).then(
      (first) => {
        setPage(first)
        setFound(first.runs)
      },
      () => undefined,
    )
  }, [api, filters])
  const more = (): void => {
    const cursor = page?.next ?? ''
    if (cursor === '') return
    void api.search(queryOf(filters, cursor)).then(
      (next) => {
        setPage(next)
        setFound((held) => [...(held ?? []), ...next.runs])
      },
      () => undefined,
    )
  }
  const shown = searching(filters) ? found : undefined
  return { filters, codes, found: shown, next: page?.next ?? '', setFilters, more }
}
