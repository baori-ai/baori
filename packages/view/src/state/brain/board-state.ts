import { GuardRefusal } from '../../data/api.js'
import {
  NOT_A_BOARD,
  type Board,
  type GroupCount,
  type KindCount,
} from '../../data/brain/board-api.js'

/** What the board is doing: asking, showing the picture, telling why it could not, or absent when not served. */
export type BoardPhase =
  | { readonly phase: 'loading' }
  | { readonly phase: 'absent' }
  | { readonly phase: 'error'; readonly sentence: string }
  | { readonly phase: 'ready'; readonly board: Board }

export type BoardAction =
  | { readonly type: 'asked' }
  | { readonly type: 'loaded'; readonly board: Board }
  | { readonly type: 'failed'; readonly sentence: string }
  | { readonly type: 'absent' }

export const firstBoard: BoardPhase = { phase: 'loading' }

/** A read that fails keeps the picture last shown beside the sentence, never an empty board. */
export function reduceBoard(state: BoardPhase, action: BoardAction): BoardPhase {
  switch (action.type) {
    case 'asked':
      return state.phase === 'ready' ? state : firstBoard
    case 'loaded':
      return { phase: 'ready', board: action.board }
    case 'failed':
      return { phase: 'error', sentence: action.sentence }
    case 'absent':
      return { phase: 'absent' }
  }
}

/** The tone of a status colour: always shown beside its text label, never alone. */
export type Tone = 'ok' | 'attention' | 'danger'

export interface ProblemRow {
  readonly key: string
  readonly label: 'Stuck' | 'No agent' | 'Join flag'
  readonly tone: Tone
  readonly kind: string
  readonly detail: string
}

const plural = (n: number, one: string, many: string): string =>
  `${String(n)} ${n === 1 ? one : many}`

/** How old a stuck thing is, in whole days. */
export const ageWords = (days: number): string => plural(days, 'day', 'days')

/** The happenings counted for a kind, in words. */
export const happeningWords = (n: number): string => plural(n, 'happening', 'happenings')

/** The problems as rows: stuck things with kind and age in days, then happenings no agent handles, then join flags. */
export function problemRows(board: Board): readonly ProblemRow[] {
  const stuck = board.stuck.map((row): ProblemRow => ({
    key: `stuck:${row.id}`,
    label: 'Stuck',
    tone: 'attention',
    kind: row.kind,
    detail: `${row.id}, ${row.state}, waiting ${ageWords(row.days)}`,
  }))
  const unhandled = board.unhandled.map((row): ProblemRow => ({
    key: `unhandled:${row.kind}:${row.what}`,
    label: 'No agent',
    tone: 'danger',
    kind: row.kind,
    detail: `${happeningWords(row.count)} of ${row.what} no agent handles`,
  }))
  const joins: ProblemRow[] =
    board.joinFlags === 0
      ? []
      : [
          {
            key: 'join',
            label: 'Join flag',
            tone: 'attention',
            kind: 'things to join',
            detail: `${plural(board.joinFlags, 'thing waits', 'things wait')} for a person to join`,
          },
        ]
  return [...stuck, ...unhandled, ...joins]
}

/** How many stuck things are left out of the rows, when the guard capped them. */
export const stuckLeftOut = (board: Board): number =>
  Math.max(board.stuckAll - board.stuck.length, 0)

/** The eight groups in the guard's order, empty ones included, so all eight always show. */
export const groupRows = (board: Board): readonly GroupCount[] => board.groups

/** The kinds under one group. */
export const kindsOf = (board: Board, group: string): readonly KindCount[] =>
  board.kinds.filter((kind) => kind.group === group)

/** The kinds no group claims, which a kind missing from brain.json would be. */
export const looseKinds = (board: Board): readonly KindCount[] =>
  board.kinds.filter((kind) => kind.group === '')

/** What the queued line says: a happening shows as queued until intake files it. */
export const queuedWords = (n: number): string =>
  n === 0
    ? 'Nothing is waiting for intake.'
    : `${happeningWords(n)} queued, waiting for intake to file.`

/** Whether a failed read means this guard serves no Brain board at all: no route, or an answer that is not one. */
export const servesNoBoard = (error: unknown): boolean =>
  (error instanceof GuardRefusal && error.status === 404) ||
  (error instanceof Error && error.message === NOT_A_BOARD)

/** The sentence a failed read shows. */
export const failureSentence = (error: unknown): string =>
  error instanceof Error ? error.message : 'The Brain board could not be read.'

/** A kind and how many of it sit in each state: signup: new 1, active 2. */
export const kindWords = (kind: KindCount): string =>
  `${kind.kind}: ${kind.states.map(({ state, count }) => `${state} ${String(count)}`).join(', ')}`
