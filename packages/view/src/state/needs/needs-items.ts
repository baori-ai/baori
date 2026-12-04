import { isLessonApproval } from '../learning/lesson-evidence.js'
import type { ParkedRow, PendingRow, RunRow } from '../run-rows.js'

/** What an agent waits on: a person's yes or no, a run parked at its budget, a write that may have happened, a lesson. */
export type NeedKind = 'approval' | 'budget' | 'parked' | 'lesson'

/** One question in the Needs you inbox, bound to its run and step. */
export interface NeedItem {
  /** The item's own key: the same question keeps the same key across reads. */
  readonly key: string
  readonly kind: NeedKind
  readonly runId: string
  readonly agent: string
  /** The step the question stands on; empty when the run's events name it, as for a budget park. */
  readonly path: string
  readonly created: string
  /** The question in plain words. */
  readonly title: string
}

const TITLES: Readonly<Record<NeedKind, string>> = {
  approval: 'An agent asks for your yes or no',
  budget: 'A run stopped at its budget',
  parked: 'Did this write happen?',
  lesson: 'Momo learned a lesson and asks to use it',
}

/** The kind's word on the item's eyebrow. */
export const KIND_WORDS: Readonly<Record<NeedKind, string>> = {
  approval: 'Approval',
  budget: 'Budget',
  parked: 'Unsure write',
  lesson: 'Lesson',
}

const BUDGET = 'budget'

const isBudgetPark = (run: RunRow): boolean =>
  run.reason === BUDGET && (run.state === 'waiting' || run.state === 'parked')

const item = (
  kind: NeedKind,
  run: Pick<NeedItem, 'runId' | 'path'>,
  rows: ReadonlyMap<string, RunRow>,
): NeedItem => {
  const row = rows.get(run.runId)
  return {
    key: `${kind}:${run.runId}:${run.path}`,
    kind,
    runId: run.runId,
    path: run.path,
    agent: row?.agent ?? '',
    created: row?.created ?? '',
    title: TITLES[kind],
  }
}

const approvalItem = (row: PendingRow, rows: ReadonlyMap<string, RunRow>): NeedItem =>
  item(isLessonApproval(row.approvers ?? []) ? 'lesson' : 'approval', row, rows)

const parkedItem = (row: ParkedRow, rows: ReadonlyMap<string, RunRow>): NeedItem =>
  item('parked', { runId: row.runId, path: row.step }, rows)

/** Newest waiting first; a question with no time stands last, in the order the guard listed it. */
const newestFirst = (a: NeedItem, b: NeedItem): number => b.created.localeCompare(a.created)

/**
 * The Needs you inbox from the lists the app already polls: open approvals (lesson approvals told apart), parked
 * writes and runs parked at their budget. It makes no read of its own.
 */
export const needsItems = (
  approvals: readonly PendingRow[],
  parked: readonly ParkedRow[],
  runs: readonly RunRow[],
): readonly NeedItem[] => {
  const rows = new Map(runs.map((run) => [run.id, run]))
  const open = approvals.filter((row) => row.status === undefined || row.status === 'pending')
  return [
    ...open.map((row) => approvalItem(row, rows)),
    ...parked.map((row) => parkedItem(row, rows)),
    ...runs.filter(isBudgetPark).map((run) => item('budget', { runId: run.id, path: '' }, rows)),
  ].sort(newestFirst)
}

/** The badge's count: every open item in the list, so the two never disagree. */
export const openCount = (items: readonly NeedItem[]): number => items.length

/** The eyebrow above an item: its agent, its step and its kind, in that order, the empty ones left out. */
export const eyebrowOf = (need: NeedItem): string =>
  [need.agent, need.path, KIND_WORDS[need.kind]].filter((part) => part !== '').join(' · ')

/** The item after this one, or the first when this one is gone; undefined when the list is empty. */
export const nextItem = (
  items: readonly NeedItem[],
  key: string | undefined,
): NeedItem | undefined => {
  const at = items.findIndex((need) => need.key === key)
  return items[at + 1] ?? items.find((need) => need.key !== key)
}

/** Whether the inbox's selected item still names the run the shared model shows, so an answer lands on it. */
export const boundTo = (need: NeedItem | undefined, runId: string | undefined): boolean =>
  need !== undefined && need.runId === runId

/** What a yes does, for the answer's side: one plain sentence per kind. */
export const YES_WORDS: Readonly<Record<NeedKind, string>> = {
  approval: 'Yes lets the agent go on with this step; no stops it here.',
  budget: 'Raising the limit lets the run go on; stopping ends it here.',
  parked: 'Say whether the write happened, so the run goes on without doing it twice.',
  lesson: 'Yes puts the lesson in use for the next runs; no leaves it out.',
}

/** What the person sees after an answer: what they said and what happens now. */
export const outcomeOf = (kind: NeedKind, status: string | undefined): string => {
  if (kind === 'budget')
    return 'Your answer reached the run. The guard keeps the new limit or stops it.'
  if (kind === 'parked')
    return 'Your answer reached the run. It goes on without doing the write twice.'
  if (status === 'declined') return 'You said no. The run stops at this step.'
  return 'You said yes. The agent goes on with this step.'
}

/** The sentence when a question closed before the person's answer landed. */
export const GONE =
  'This question is no longer open: it was answered elsewhere, timed out or the run ended.'
