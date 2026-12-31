import type { Plan } from '@baori/contract'

import { isLessonApproval } from '../learning/lesson-evidence.js'
import { agentWords, approvalQuestion, stepWords } from './need-words.js'
import type { ParkedRow, PendingRow, RunRow } from '../run-rows.js'

/**
 * What an agent waits on: a person's yes or no, a run parked at its budget, a write that may have happened, a lesson, or
 * a run no version may finish any more.
 */
export type NeedKind = 'approval' | 'budget' | 'parked' | 'lesson' | 'version'

/** One question in the Needs you inbox, bound to its run and step. */
export interface NeedItem {
  /** The item's own key: the same question keeps the same key across reads. */
  readonly key: string
  readonly kind: NeedKind
  readonly runId: string
  readonly agent: string
  /** The step the question stands on; empty when the run's events name it, as for a budget or version park. */
  readonly path: string
  readonly created: string
  /** The question in plain words. */
  readonly title: string
  /** Who asks and where, in plain words: "Refund agent · step 9 of 16 · When order total is over 100". */
  readonly eyebrow: string
  /** When the question closes by itself, as the guard lists it. */
  readonly expiresAt?: string | undefined
}

const TITLES: Readonly<Record<NeedKind, string>> = {
  approval: 'An agent asks for your yes or no',
  budget: 'A run stopped at its budget',
  parked: 'Did this write happen?',
  lesson: 'Momo learned a lesson and asks to use it',
  version: 'A run can no longer go on',
}

/** The kind's word on the item's eyebrow. */
const KIND_WORDS: Readonly<Record<NeedKind, string>> = {
  approval: 'Approval',
  budget: 'Budget',
  parked: 'Unsure write',
  lesson: 'Lesson',
  version: 'Version gone',
}

const BUDGET = 'budget'

const isBudgetPark = (run: RunRow): boolean =>
  run.reason === BUDGET && (run.state === 'waiting' || run.state === 'parked')

const isVersionPark = (run: RunRow): boolean =>
  run.reason === 'version-unavailable' && run.state === 'parked'

interface Lists {
  readonly rows: ReadonlyMap<string, RunRow>
  /** The plan shown, used for the words only when it is the asking run's own agent's. */
  readonly plan: Plan | undefined
}

const item = (
  kind: NeedKind,
  run: Pick<NeedItem, 'runId' | 'path'> & { readonly expiresAt?: string | undefined },
  { rows, plan }: Lists,
): NeedItem => {
  const row = rows.get(run.runId)
  const agent = row?.agent ?? ''
  const own = plan?.agent === agent ? plan : undefined
  const where = stepWords(own, run.path) ?? KIND_WORDS[kind]
  return {
    key: `${kind}:${run.runId}:${run.path}`,
    kind,
    runId: run.runId,
    path: run.path,
    agent,
    created: row?.created ?? '',
    title: (kind === 'approval' ? approvalQuestion(own, run.path) : undefined) ?? TITLES[kind],
    eyebrow: [agentWords(agent), where].filter((part) => part !== '').join(' · '),
    expiresAt: run.expiresAt,
  }
}

const approvalItem = (row: PendingRow, lists: Lists): NeedItem =>
  item(isLessonApproval(row.approvers ?? []) ? 'lesson' : 'approval', row, lists)

const parkedItem = (row: ParkedRow, lists: Lists): NeedItem =>
  item('parked', { runId: row.runId, path: row.step }, lists)

/** Newest waiting first; a question with no time stands last, in the order the guard listed it. */
const newestFirst = (a: NeedItem, b: NeedItem): number => b.created.localeCompare(a.created)

/**
 * The Needs you inbox from the lists the app already polls: open approvals (lesson approvals told apart), parked
 * writes, runs parked at their budget and runs whose version is gone. It makes no read of its own.
 */
export const needsItemsFor =
  (plan: Plan | undefined) =>
  (
    approvals: readonly PendingRow[],
    parked: readonly ParkedRow[],
    runs: readonly RunRow[],
  ): readonly NeedItem[] => {
    const lists: Lists = { rows: new Map(runs.map((run) => [run.id, run])), plan }
    const open = approvals.filter((row) => row.status === undefined || row.status === 'pending')
    return [
      ...open.map((row) => approvalItem(row, lists)),
      ...parked.map((row) => parkedItem(row, lists)),
      ...runs.filter(isBudgetPark).map((run) => item('budget', { runId: run.id, path: '' }, lists)),
      ...runs
        .filter(isVersionPark)
        .map((run) => item('version', { runId: run.id, path: '' }, lists)),
    ].sort(newestFirst)
  }

/** The inbox with no plan at hand: every item says its agent and its kind. */
export const needsItems = needsItemsFor(undefined)

/** The badge's count: every open item in the list, so the two never disagree. */
export const openCount = (items: readonly NeedItem[]): number => items.length

/** The eyebrow above an item: who asks, then the step in plain words, or its kind when the plan does not hold it. */
export const eyebrowOf = (need: NeedItem): string => need.eyebrow

/** The item after this one, or the first when this one is gone; undefined when the list is empty. */
export const nextItem = (
  items: readonly NeedItem[],
  key: string | undefined,
): NeedItem | undefined => {
  const at = items.findIndex((need) => need.key === key)
  return items[at + 1] ?? items.find((need) => need.key !== key)
}

/** What a yes does, for the answer's side: one plain sentence per kind. */
export const YES_WORDS: Readonly<Record<NeedKind, string>> = {
  approval: 'Yes lets the agent go on with this step; no stops it here.',
  budget:
    'Raising the limit lets the run go on, finishing the step ends it after that step, and stopping ends it here.',
  parked: 'Say whether the write happened, so the run goes on without doing it twice.',
  lesson: 'Yes puts the lesson in use for the next runs; no leaves it out.',
  version:
    'There is nothing to answer. Start the work again if it is still needed. To end this run, hold it under Controls and cancel it there, or cancel the waiting runs of its release at the location gate.',
}

/** What the person sees after an answer: what they said and what happens now. */
export const outcomeOf = (kind: NeedKind, status: string | undefined): string => {
  if (kind === 'budget')
    return 'Your answer reached the run. The guard keeps the new limit, ends the run after this step or stops it.'
  if (kind === 'parked')
    return 'Your answer reached the run. It goes on without doing the write twice.'
  if (status === 'declined') return 'You said no. The run stops at this step.'
  return 'You said yes. The agent goes on with this step.'
}

/** The sentence when a question closed before the person's answer landed. */
export const GONE =
  'This question is no longer open: it was answered elsewhere, timed out or the run ended.'
