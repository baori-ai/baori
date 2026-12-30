import type { Actor } from '../actor.js'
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
  readonly actor?: Actor
}

/** Run history's rows split as the page shows them: the runs that need a person on top, then the rest. */
export interface HistoryList {
  readonly needs: readonly HistoryRow[]
  readonly rest: readonly HistoryRow[]
}

/** A run status in plain words, and the icon its chip carries. */
export interface StatusWords {
  readonly word: string
  readonly icon:
    | 'play'
    | 'user-check'
    | 'clock'
    | 'check'
    | 'octagon'
    | 'alert'
    | 'info'
    | 'pause'
    | 'ban'
    | 'skip'
}

const STATUS_WORDS: Readonly<Record<string, StatusWords>> = {
  running: { word: 'Running', icon: 'play' },
  waiting: { word: 'Needs you', icon: 'user-check' },
  parked: { word: 'Parked', icon: 'clock' },
  completed: { word: 'Finished', icon: 'check' },
  failed: { word: 'Failed', icon: 'alert' },
  stopped: { word: 'Stopped', icon: 'octagon' },
  queued: { word: 'Queued for later', icon: 'pause' },
  held: { word: 'Held', icon: 'ban' },
  skipped: { word: 'Skipped', icon: 'skip' },
}

/** A run status in plain words with its icon; a status this view does not know says itself. */
export const statusWords = (status: string): StatusWords =>
  STATUS_WORDS[status] ?? { word: status, icon: 'info' }

/** The status chips, in the order they stand: All, then each guard search status by its plain word. */
export const STATUS_CHIPS = [
  '',
  'waiting',
  'running',
  'completed',
  'failed',
  'stopped',
  'parked',
  'queued',
] as const

/** A chip's label with its count of loaded runs: "All 12", "Needs you 2". */
export const chipLabel = (status: string, rows: readonly HistoryRow[]): string => {
  const count = status === '' ? rows.length : rows.filter((row) => row.status === status).length
  return `${status === '' ? 'All' : statusWords(status).word} ${String(count)}`
}

/** How long a run took, in plain words, when the list says. */
export const tookWords = (ms: number | undefined): string => {
  if (ms === undefined) return ''
  if (ms < 60_000) return `${String(Math.max(1, Math.round(ms / 1000)))} s`
  return `${String(Math.round(ms / 60_000))} min`
}

/** When a run started, in UTC to the minute, the one form the table and the drawer show. */
export const startedAt = (created: string): string => {
  const at = Date.parse(created)
  return Number.isNaN(at)
    ? 'not recorded'
    : new Date(at).toISOString().replace('T', ' ').slice(0, 16)
}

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
  ...(run.actor === undefined ? {} : { actor: run.actor }),
})

/** A row from a guard search page. */
export const rowOfFound = (run: FoundRun): HistoryRow => ({
  id: run.id,
  agent: run.agent,
  status: run.state,
  created: run.created,
  ...(run.actor === undefined ? {} : { actor: run.actor }),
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

const WHY_WORDS: Readonly<Record<string, string>> = {
  completed: 'It finished every step.',
  stopped: 'A person or a control stopped it.',
  failed: 'It failed.',
  waiting: 'It waits for a person.',
  queued: 'Pause is in force, so it starts once Pause is undone.',
  held: 'Emergency stop holds it until a person releases or cancels it.',
  skipped: 'Its scheduled time started nothing.',
}

/** Why a run stopped, in one sentence: its error code and the catalog's description, or its status. */
export const whyStopped = (row: HistoryRow, description: string | undefined): string => {
  if (row.errorCode !== undefined)
    return description === undefined ? row.errorCode : `${row.errorCode}: ${description}`
  return WHY_WORDS[row.status] ?? `It is ${row.status}.`
}
