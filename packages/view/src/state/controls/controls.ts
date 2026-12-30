import type { Control, ControlAction, Controls, ControlTable } from '@baori/contract'
import { controlTable } from '@baori/contract/controls'

import { capacityLines, lastKnownLines } from './capacity.js'

/** A move a person can press: a control or its undo. */
export type Move = Exclude<ControlAction, 'release' | 'cancel'>

/** The moves allowed from each state in force, in the order the buttons stand. */
const MOVES: Readonly<Record<Control, readonly Move[]>> = {
  none: ['pause', 'stop', 'emergencyStop'],
  pause: ['unpause', 'stop', 'emergencyStop'],
  stop: ['undoStop', 'emergencyStop'],
  emergencyStop: ['undoEmergencyStop'],
}

/** The moves a person may press now; a state the view does not know offers none. */
export const movesFrom = (action: Control | undefined): readonly Move[] =>
  action === undefined ? [] : MOVES[action]

/** Stop and Emergency stop ask to confirm; Pause and every undo apply at once. */
export const asksConfirm = (move: Move): boolean => move === 'stop' || move === 'emergencyStop'

/** The section 3 word of a control or an undo, read from the B7 table. */
export const moveName = (move: Move, table: ControlTable = controlTable): string => {
  for (const row of table.rows) {
    if (row.action === move) return row.name
    if (row.undo === move) return row.undoName
  }
  return move
}

/** An action's row of the B7 table, column by column, in its exact words. */
export const rowWords = (action: string, table: ControlTable = controlTable): readonly string[] => {
  const row = table.rows.find((found) => found.action === action)
  if (row === undefined) return []
  return table.columns.map((column) => `${column.name}: ${row.cells[column.id]}`)
}

/** The most characters a reason keeps. */
export const REASON_LIMIT = 500

/** A reason as plain text: control characters dropped, trimmed, and at most REASON_LIMIT characters. */
export const cleanReason = (reason: string): string =>
  Array.from(reason.replace(/\p{Cc}/gu, '').trim())
    .slice(0, REASON_LIMIT)
    .join('')

/** What the banner says. */
export interface Banner {
  readonly tone: 'attention' | 'info' | 'danger'
  readonly lines: readonly string[]
}

export const UNKNOWN =
  'The control state is unknown: the guard did not answer, so no control can be shown as in force or not.'

const toneOf = (action: Control): Banner['tone'] =>
  action === 'emergencyStop' ? 'danger' : 'attention'

/** The banner: the state in force, who applied it, when, the reason, and the action's row of the B7 table. */
export const bannerOf = (read: Controls | undefined, last?: Controls): Banner => {
  if (read === undefined) return { tone: 'attention', lines: [UNKNOWN, ...lastKnownLines(last)] }
  const { state, table } = read
  if (state.action === 'none') return { tone: 'info', lines: ['No control is in force.'] }
  const name = table.rows.find((row) => row.action === state.action)?.name ?? state.action
  const by = state.who === undefined ? '' : `, applied by ${state.who}`
  const at = state.at === undefined ? '' : ` at ${state.at}`
  const reason = state.reason === undefined ? [] : [`Reason: ${cleanReason(state.reason)}`]
  return {
    tone: toneOf(state.action),
    lines: [
      `${name} is in force${by}${at}.`,
      ...capacityLines(read),
      ...reason,
      ...rowWords(state.action, table),
    ],
  }
}

/** Release opens once Emergency stop is undone and runs are still held. */
export const offersRelease = (read: Controls | undefined): boolean =>
  read !== undefined && read.state.action !== 'emergencyStop' && (read.heldRuns?.length ?? 0) > 0

/** The guard state in the sidebar's plain words, with the icon it stands beside. */
export interface GuardState {
  readonly words: string
  readonly icon: 'play' | 'pause' | 'square' | 'octagon' | 'alert'
  readonly action: Control | 'unknown'
}

const STATE_WORDS: Readonly<Record<Control, Omit<GuardState, 'action'>>> = {
  none: { words: 'All agents running', icon: 'play' },
  pause: { words: 'Paused', icon: 'pause' },
  stop: { words: 'Stopped', icon: 'square' },
  emergencyStop: { words: 'Emergency stop', icon: 'octagon' },
}

/** The sidebar's guard state, from the one shared controls read; an unknown read says it is not known. */
export const guardStateWords = (read: Controls | undefined): GuardState =>
  read === undefined
    ? { words: UNKNOWN, icon: 'alert', action: 'unknown' }
    : { ...STATE_WORDS[read.state.action], action: read.state.action }

/** What the Controls page's state card says: its title, the lines under it, and the undo it offers. */
export interface StateCard {
  readonly state: Control | 'unknown'
  readonly title: string
  readonly lines: readonly string[]
  readonly undo: Move | undefined
}

const CARD_TITLES: Readonly<Record<Control, string>> = {
  none: 'Everything is running normally',
  pause: 'Agents are paused',
  stop: 'Agents are stopped',
  emergencyStop: 'Emergency stop is on',
}

const UNDOS: Readonly<Record<Control, Move | undefined>> = {
  none: undefined,
  pause: 'unpause',
  stop: 'undoStop',
  emergencyStop: 'undoEmergencyStop',
}

/** The state card: everything normal, or the control in force with who, when, the reason, its row and its undo. */
export const stateCard = (read: Controls | undefined, last?: Controls): StateCard => {
  if (read === undefined)
    return {
      state: 'unknown',
      title: 'Not known',
      lines: bannerOf(read, last).lines,
      undo: undefined,
    }
  const { action } = read.state
  const lines =
    action === 'none'
      ? ['No control is in force. Agents start runs and finish them by themselves.']
      : bannerOf(read).lines
  return { state: action, title: CARD_TITLES[action], lines, undo: UNDOS[action] }
}

/** The three control cards, in the order they stand, each with one plain sentence of what it does. */
export const CONTROL_CARDS: readonly {
  readonly move: Exclude<Control, 'none'>
  readonly what: string
}[] = [
  { move: 'pause', what: 'No new runs start. Runs already going finish their work.' },
  {
    move: 'stop',
    what: 'Nothing new starts, and runs stop at their next step. Nothing already done is undone.',
  },
  {
    move: 'emergencyStop',
    what: 'New runs are refused at once, and running work stops at its next checkpoint. Runs are held so a person can release or cancel each one.',
  },
]

/** Whether a move is offered now: only the moves allowed from the control in force, none while it is unknown. */
export const offered = (read: Controls | undefined, move: Move): boolean =>
  movesFrom(read?.state.action).includes(move)

/** One cell of a control card: what the control does to one kind of work. */
export interface CardRow {
  readonly name: string
  readonly cell: string
}

/** The three B7 cells a control card shows: new runs, running work and parked runs, in the table's own words. */
export const cardRows = (
  action: Control,
  table: ControlTable = controlTable,
): readonly CardRow[] => {
  const row = table.rows.find((found) => found.action === action)
  if (row === undefined) return []
  return table.columns
    .slice(0, 3)
    .map((column) => ({ name: column.name, cell: row.cells[column.id] }))
}
