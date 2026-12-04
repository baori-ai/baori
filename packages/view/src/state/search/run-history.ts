import type { RunRow } from '../run-rows.js'
import type { FoundRun } from './run-search.js'

/** One row of Run history, from the polled run list or a guard search page. */
export interface HistoryRow {
  readonly id: string
  readonly agent: string
  readonly status: string
  readonly created: string
  readonly errorCode?: string
  readonly durationMs?: number
}

/** Run history's rows split as the page shows them: the runs that need a person on top, then the rest. */
export interface HistoryList {
  readonly needs: readonly HistoryRow[]
  readonly rest: readonly HistoryRow[]
}

/** The status chips, in the order they stand, each one guard search status. */
export const STATUS_CHIPS = [
  'running',
  'waiting',
  'parked',
  'completed',
  'stopped',
  'failed',
] as const

/** The time choices, each mapped onto the guard search's from filter. */
export const TIME_CHOICES = [
  { id: '', label: 'Any time', days: 0 },
  { id: 'today', label: 'Today', days: 1 },
  { id: 'week', label: 'Last 7 days', days: 7 },
  { id: 'month', label: 'Last 30 days', days: 30 },
] as const

export type TimeChoice = (typeof TIME_CHOICES)[number]['id']

const DAY_MS = 86_400_000

/** The from filter of a time choice: midnight today, or that many days back; empty for any time. */
export const fromOf = (choice: TimeChoice, now: Date): string => {
  const found = TIME_CHOICES.find(({ id }) => id === choice)
  if (found === undefined || found.days === 0) return ''
  const midnight = new Date(now)
  midnight.setUTCHours(0, 0, 0, 0)
  return new Date(midnight.getTime() - (found.days - 1) * DAY_MS).toISOString()
}

/** A row from the polled run list. */
export const rowOfRun = (run: RunRow): HistoryRow => ({
  id: run.id,
  agent: run.agent,
  status: run.state,
  created: run.created,
  durationMs: run.durationMs,
})

/** A row from a guard search page. */
export const rowOfFound = (run: FoundRun): HistoryRow => ({
  id: run.id,
  agent: run.agent,
  status: run.status,
  created: run.created,
  ...(run.errorCode === undefined ? {} : { errorCode: run.errorCode }),
})

/** Whether a row matches the search box: every word in its run id, agent or error code, any case. */
export const matchesText = (row: HistoryRow, text: string): boolean => {
  const words = text
    .toLowerCase()
    .split(/\s+/u)
    .filter((word) => word !== '')
  const hay = [row.id, row.agent, row.errorCode ?? ''].join(' ').toLowerCase()
  return words.every((word) => hay.includes(word))
}

const newestFirst = (a: HistoryRow, b: HistoryRow): number => b.created.localeCompare(a.created)

/**
 * Run history from the loaded rows only: filtered on the device by the search box, newest first, the runs that need a
 * person on top. It makes no read.
 */
export const runHistory = (
  rows: readonly HistoryRow[],
  waiting: ReadonlySet<string>,
  text: string,
): HistoryList => {
  const shown = rows.filter((row) => matchesText(row, text)).sort(newestFirst)
  return {
    needs: shown.filter((row) => waiting.has(row.id)),
    rest: shown.filter((row) => !waiting.has(row.id)),
  }
}

/** A finished run replays; a run still going is watched live. */
export const watchWord = (status: string): string =>
  status === 'running' || status === 'waiting' || status === 'parked'
    ? 'Watch it live'
    : 'Replay in the living view'

/** Why a run stopped, in one sentence: its error code and the catalog's description, or its status. */
export const whyStopped = (row: HistoryRow, description: string | undefined): string => {
  if (row.errorCode !== undefined)
    return description === undefined ? row.errorCode : `${row.errorCode}: ${description}`
  if (row.status === 'completed') return 'It finished every step.'
  if (row.status === 'stopped') return 'A person or a control stopped it.'
  return `It is ${row.status}.`
}
