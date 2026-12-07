/**
 * The learned list as data, apart from any screen: what was learned, where each entry came from, its evidence, who
 * approved it and its earlier versions, with switch off and undo. A change runs only after the person confirms with
 * step-up; when it passes the new version is live, said in a polite live region and focus goes back to the action,
 * and when it fails or expires nothing changes and the versions list comes back.
 */

import { LEARNED_WORDS, focusKey, saidAfter } from './learned-words.js'

export { LEARNED_WORDS, entryName, focusKey, originText, stateText } from './learned-words.js'

/** One learned entry version as GET /api/learning/learned gives it. */
export interface LearnedRow {
  readonly id: string
  readonly family: string
  readonly set: string
  readonly entry: string
  readonly version: number
  readonly origin: string
  readonly state: string
  readonly lesson?: string
  readonly evidence: readonly string[]
  readonly approvedBy?: string
  readonly writtenBy?: string
  readonly undoOf?: number
  readonly at: string
  /** The entry's own content as the guard keeps it; a lesson's plain text is read from it. */
  readonly body?: unknown
}

/** A change a person makes to a learned entry. */
export type EntryAction = 'undo' | 'off'

export type LearnedStatus = 'loading' | 'empty' | 'error' | 'ready' | 'partial'

/** The earlier versions of the one entry whose list is open. */
export interface OpenVersions {
  readonly id: string
  readonly status: 'loading' | 'open' | 'error'
  readonly rows: readonly LearnedRow[]
}

export interface LearnedState {
  readonly status: LearnedStatus
  readonly rows: readonly LearnedRow[]
  readonly cursor: string
  readonly versions?: OpenVersions | undefined
  readonly busy?: string | undefined
  readonly said: string
  readonly problem?: string | undefined
  readonly focus?: string | undefined
}

export type LearnedEvent =
  | { readonly type: 'loaded'; readonly rows: readonly LearnedRow[]; readonly cursor: string }
  | { readonly type: 'failed' }
  | { readonly type: 'more' }
  | { readonly type: 'versions'; readonly id: string }
  | { readonly type: 'versionsLoaded'; readonly id: string; readonly rows: readonly LearnedRow[] }
  | { readonly type: 'versionsFailed'; readonly id: string }
  | { readonly type: 'closeVersions' }
  | { readonly type: 'changing'; readonly id: string; readonly action: EntryAction }
  | {
      readonly type: 'changed'
      readonly id: string
      readonly action: EntryAction
      readonly row: LearnedRow
    }
  | {
      readonly type: 'refused'
      readonly id: string
      readonly action: EntryAction
      readonly sentence: string
    }

/** A lesson's switch, read from its row as the guard confirmed it: never on unless the guard says it is in use. */
export interface LessonSwitch {
  readonly on: boolean
  /** Only a lesson in use can be switched, and only off; it comes back on only through Go back. */
  readonly can: boolean
  /** Whether the guard offers Go back, to the earlier version. */
  readonly goBack: boolean
  /** One plain line saying why the switch cannot be pressed. */
  readonly why: string | undefined
}

/** switchOf reads a lesson's switch from its row: in use is on, anything else is off, greyed and says why. */
export const switchOf = (row: LearnedRow): LessonSwitch => {
  const goBack = row.version >= 2
  if (row.state === 'approved') return { on: true, can: true, goBack, why: undefined }
  return {
    on: false,
    can: false,
    goBack,
    why: goBack ? LEARNED_WORDS.offBack : LEARNED_WORDS.offNone,
  }
}

/** The page's two lists: the lessons in use and the ones switched off; a lesson still waiting shows in Needs you. */
export const lessonGroups = (
  rows: readonly LearnedRow[],
): { readonly inUse: readonly LearnedRow[]; readonly off: readonly LearnedRow[] } => ({
  inUse: rows.filter(({ state }) => state === 'approved'),
  off: rows.filter(({ state }) => state === 'off'),
})

export const initialLearned: LearnedState = { status: 'loading', rows: [], cursor: '', said: '' }

const loaded = (state: LearnedState, rows: readonly LearnedRow[], cursor: string): LearnedState => {
  const all = [...state.rows, ...rows]
  return { ...state, rows: all, cursor, status: all.length === 0 ? 'empty' : 'ready' }
}

const replaced = (state: LearnedState, id: string, row: LearnedRow): readonly LearnedRow[] =>
  state.rows.map((held) => (held.id === id ? row : held))

const versionsOf = (state: LearnedState, id: string): OpenVersions | undefined =>
  state.versions?.id === id ? state.versions : undefined

type ListEvent = Extract<LearnedEvent, { readonly type: 'loaded' | 'failed' | 'more' }>
type VersionsEvent = Extract<
  LearnedEvent,
  { readonly type: 'versions' | 'versionsLoaded' | 'versionsFailed' | 'closeVersions' }
>
type ChangeEvent = Extract<LearnedEvent, { readonly type: 'changing' | 'changed' | 'refused' }>

const reduceList = (state: LearnedState, event: ListEvent): LearnedState => {
  if (event.type === 'loaded') return loaded(state, event.rows, event.cursor)
  if (event.type === 'failed')
    return { ...state, status: state.rows.length === 0 ? 'error' : 'partial' }
  return { ...state, status: state.rows.length === 0 ? 'loading' : state.status }
}

const VERSION_STATUS = {
  versions: 'loading',
  versionsLoaded: 'open',
  versionsFailed: 'error',
} as const

const reduceVersions = (state: LearnedState, event: VersionsEvent): LearnedState =>
  event.type === 'closeVersions'
    ? { ...state, versions: undefined }
    : {
        ...state,
        versions: {
          id: event.id,
          status: VERSION_STATUS[event.type],
          rows: event.type === 'versionsLoaded' ? event.rows : [],
        },
      }

const reduceChange = (state: LearnedState, event: ChangeEvent): LearnedState => {
  const key = focusKey(event.id, event.action)
  if (event.type === 'changing') return { ...state, busy: key, problem: undefined, said: '' }
  if (event.type === 'changed')
    return {
      ...state,
      busy: undefined,
      problem: undefined,
      rows: replaced(state, event.id, event.row),
      versions: undefined,
      said: saidAfter(event.action, event.row),
      focus: key,
    }
  return {
    ...state,
    busy: undefined,
    versions: versionsOf(state, event.id) ?? { id: event.id, status: 'loading', rows: [] },
    problem: `${LEARNED_WORDS.unchanged} ${event.sentence}`,
    focus: key,
  }
}

const isList = (event: LearnedEvent): event is ListEvent =>
  event.type === 'loaded' || event.type === 'failed' || event.type === 'more'

const isChange = (event: LearnedEvent): event is ChangeEvent =>
  event.type === 'changing' || event.type === 'changed' || event.type === 'refused'

/** reduceLearned moves the learned list by one event. */
export const reduceLearned = (state: LearnedState, event: LearnedEvent): LearnedState => {
  if (isList(event)) return reduceList(state, event)
  if (isChange(event)) return reduceChange(state, event)
  return reduceVersions(state, event)
}
