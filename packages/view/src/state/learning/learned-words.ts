import type { EntryAction, LearnedRow } from './learned.js'

/** The learned list's words, each state with its own. */
export const LEARNED_WORDS = {
  title: 'What Momo learned',
  loading: 'Loading what Momo learned.',
  empty: 'Nothing learned yet. Lessons appear here once a person approves them.',
  error: 'What Momo learned could not be loaded. Nothing was changed.',
  partial: 'Only part of the list loaded. The rest could not be read.',
  partialLead: 'Partly loaded.',
  retry: 'Try again',
  more: 'Load more',
  versions: 'Earlier versions',
  hideVersions: 'Hide earlier versions',
  versionsLoading: 'Loading the earlier versions.',
  versionsError: 'The earlier versions could not be loaded.',
  undo: 'Undo to the earlier version',
  off: 'Switch off',
  origin: 'Origin',
  evidence: 'Evidence',
  approver: 'Approved by',
  version: 'Version',
  noEvidence: 'none',
  nobody: 'not approved yet',
  unchanged: 'Nothing changed.',
  inUse: 'In use',
  switchedOff: 'Switched off',
  goBack: 'Go back',
  offBack: 'Switched off. Open it and press Go back to use it again.',
  offNone: 'Switched off. It cannot be turned back on here.',
  details: 'Show where it came from',
  waiting: 'A new lesson waits for your approval',
  review: 'Review it in Needs you',
} as const

const ORIGIN_WORDS: Readonly<Record<string, string>> = {
  learned: 'Learned from a lesson',
  person: 'Brought in by a person',
  run: 'Written by a run',
}

const STATE_WORDS: Readonly<Record<string, string>> = {
  approved: 'Live',
  waiting: 'Waiting for approval',
  off: 'Switched off',
}

/** originText says where an entry came from in words. */
export const originText = (origin: string): string => ORIGIN_WORDS[origin] ?? origin

/** stateText says an entry's state in words, never by colour alone. */
export const stateText = (state: string): string => STATE_WORDS[state] ?? state

/** entryName names an entry by its set and entry. */
export const entryName = (row: LearnedRow): string => `${row.set} / ${row.entry}`

const firstLine = (text: unknown): string | undefined => {
  if (typeof text !== 'string') return undefined
  return text
    .split('\n')
    .map((one) => one.trim())
    .find((one) => one !== '')
}

const fieldOf = (body: unknown, name: 'title' | 'content'): unknown =>
  typeof body === 'object' && body !== null ? (body as Record<string, unknown>)[name] : undefined

/**
 * lessonText is a lesson in plain words from its own body: its title, else the first line of its content, else the
 * body when it is text; an entry whose body says none of these is named by its set and entry.
 */
export const lessonText = (row: LearnedRow): string =>
  firstLine(fieldOf(row.body, 'title')) ??
  firstLine(fieldOf(row.body, 'content')) ??
  firstLine(row.body) ??
  entryName(row)

/** focusKey names the one action button focus returns to. */
export const focusKey = (id: string, action: EntryAction): string => `${action}:${id}`

/** saidAfter is the polite announcement of a change that passed step-up. */
export const saidAfter = (action: EntryAction, row: LearnedRow): string =>
  action === 'undo'
    ? `Undone. ${entryName(row)} is back at its earlier version, live now as version ${String(row.version)}.`
    : `Switched off. ${entryName(row)} is no longer read by any agent.`
