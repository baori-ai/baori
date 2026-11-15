/** The run search filters, in the order the bar shows them: agent, status, error code, time. */
export interface RunFilters {
  readonly agent: string
  readonly status: string
  readonly code: string
  readonly from: string
  readonly to: string
}

const FILTER_KEYS = ['agent', 'status', 'code', 'from', 'to'] as const

export const NO_FILTERS: RunFilters = { agent: '', status: '', code: '', from: '', to: '' }

/** One run as a search page holds it. */
export interface FoundRun {
  readonly id: string
  readonly agent: string
  readonly status: string
  readonly errorCode?: string
  readonly created: string
  readonly cost: RunCost
}

/** A run's model cost, summed from its usage events by the guard. */
export interface RunCost {
  readonly amount: number
  readonly currency?: string
  readonly tokens: number
  readonly called: boolean
  readonly unknown?: boolean
}

export interface CodeCount {
  readonly code: string
  readonly runs: number
}

/** The filters a page address holds, so a search is a link. */
export const filtersOf = (search: string): RunFilters => {
  const read = new URLSearchParams(search)
  return Object.fromEntries(
    FILTER_KEYS.map((key) => [key, read.get(key) ?? '']),
  ) as unknown as RunFilters
}

/** The query of filters, empty ones left out, with the cursor of the next page when there is one. */
export const queryOf = (filters: RunFilters, cursor = ''): string => {
  const query = new URLSearchParams()
  for (const key of FILTER_KEYS) if (filters[key] !== '') query.set(key, filters[key])
  if (cursor !== '') query.set('cursor', cursor)
  return query.toString()
}

/** A page address with the filters set in it and every other part of it kept. */
export const addressWith = (search: string, filters: RunFilters): string => {
  const kept = new URLSearchParams(search)
  for (const key of FILTER_KEYS)
    if (filters[key] === '') kept.delete(key)
    else kept.set(key, filters[key])
  const query = kept.toString()
  return query === '' ? '' : `?${query}`
}

export const searching = (filters: RunFilters): boolean =>
  FILTER_KEYS.some((key) => filters[key] !== '')

/** A changed filter starts the search again from its first page. */
export const withFilter = (
  filters: RunFilters,
  key: keyof RunFilters,
  value: string,
): RunFilters => ({
  ...filters,
  [key]: value,
})

const AMOUNT = new Intl.NumberFormat('en', { maximumFractionDigits: 4, minimumFractionDigits: 2 })

/** The cost a row shows: a dash with its reason when unknown, zero only for a run that called no model. */
export const costText = (cost: RunCost): { readonly text: string; readonly reason?: string } => {
  if (cost.unknown === true)
    return { text: '–', reason: 'a model call reported no usage, so its cost is not known' }
  const amount = AMOUNT.format(cost.called ? cost.amount : 0)
  return { text: cost.currency === undefined ? amount : `${amount} ${cost.currency}` }
}

/** A picker line for an error code: the code and how many runs ended with it. */
export const codeLabel = ({ code, runs }: CodeCount): string =>
  `${code} (${String(runs)} ${runs === 1 ? 'run' : 'runs'})`
