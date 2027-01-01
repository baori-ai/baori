import type { PendingRow } from '../run-rows.js'
import type { ApprovalState } from '../run-state.js'
import type { ViewState } from '../view-state.js'
import type { NeedItem } from './needs-items.js'

/** What the answer side reads of the shared model: the shown run, its state and the lists the app already polls. */
export type Shown = Pick<ViewState, 'runId' | 'run' | 'approvals' | 'parked'>

const timeOf = (text: string | undefined): number | undefined => {
  const at = text === undefined ? Number.NaN : Date.parse(text)
  return Number.isFinite(at) ? at : undefined
}

/** An open approval as the polled list holds it, in the shape the answer card reads: what it shows, proposes and asks. */
export const approvalOfRow = (row: PendingRow): ApprovalState => {
  const expiresAt = timeOf(row.expiresAt)
  return {
    path: row.path,
    id: row.id,
    status: 'pending',
    approvers: row.approvers ?? [],
    count: 1,
    shows: row.shows ?? {},
    proposed: row.proposed ?? {},
    canChange: row.canChange ?? [],
    bound: false,
    notes: [],
    ...(expiresAt === undefined ? {} : { expiresAt }),
  }
}

const asks = (need: NeedItem): boolean => need.kind === 'approval' || need.kind === 'lesson'

/** The polled row of the selected approval, on the run the shared model shows. */
const rowOf = (shown: Shown, need: NeedItem): PendingRow | undefined =>
  shown.approvals.find(({ runId, path }) => runId === need.runId && path === need.path)

/**
 * The shared model with the selected approval in its run's state. A run told beat by beat may not have reached the
 * question yet, so the polled list fills it in; the run's own events win once they hold it. Another run's is never
 * added.
 */
export const withNeed = <S extends Shown>(shown: S, need: NeedItem | undefined): S => {
  if (need === undefined || !asks(need) || need.runId !== shown.runId) return shown
  if (shown.run.approvals[need.path] !== undefined) return shown
  const row = rowOf(shown, need)
  if (row === undefined) return shown
  const approvals = { ...shown.run.approvals, [need.path]: approvalOfRow(row) }
  return { ...shown, run: { ...shown.run, approvals } }
}

/** Whether the card the question needs has its data in the state it reads, so it never shows empty. */
export const needLoaded = (shown: Shown, need: NeedItem): boolean => {
  if (asks(need)) return withNeed(shown, need).run.approvals[need.path] !== undefined
  if (need.kind === 'parked')
    return shown.parked.some(({ runId, step }) => runId === need.runId && step === need.path)
  return need.kind === 'version' || shown.run.budget !== undefined
}

/**
 * Whether the inbox's selected item names the run the shared model shows and its card's data is there, so an answer
 * lands on it and the card is never drawn empty.
 */
export const boundTo = (need: NeedItem | undefined, shown: Shown): boolean =>
  need !== undefined && need.runId === shown.runId && needLoaded(shown, need)
