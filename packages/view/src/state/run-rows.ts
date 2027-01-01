import type { Actor } from './actor.js'
import type { RunCost } from './search/run-search.js'

export interface RunRow {
  readonly id: string
  readonly agent: string
  readonly state: string
  readonly created: string
  readonly durationMs: number
  readonly spend: number | null
  readonly currency?: string
  readonly pendingApprovals: number
  readonly actor?: Actor
  readonly reason?: string
  /** The guard's sum of the run's own model calls: called is true once a real model was called. */
  readonly cost?: RunCost
}

/** Whether the run itself records that a real model was called; a run on fakes only records none. */
export function calledModel(run: RunRow | undefined): boolean {
  return run?.cost?.called === true
}

export interface PendingRow {
  readonly id: string
  readonly runId: string
  readonly path: string
  readonly revision: number
  /** The people slots the approval asks, as GET /api/approvals lists them. */
  readonly approvers?: readonly string[]
  readonly status?: string
  readonly canChange?: readonly string[]
  readonly proposed?: Readonly<Record<string, unknown>>
  readonly agreed?: Readonly<Record<string, unknown>>
  readonly shows?: Readonly<Record<string, unknown>>
  readonly expiresAt?: string
}

export interface ParkedRow {
  readonly runId: string
  readonly step: string
  readonly tool: string
  readonly operationId: string
  readonly unknown: string
  readonly needs?: readonly string[]
}

export interface RailRow extends RunRow {
  readonly rank: 'pending' | 'parked' | 'rest'
}

const stub = (id: string, state: string, pendingApprovals: number): RunRow => ({
  id,
  agent: '',
  state,
  created: '',
  durationMs: 0,
  spend: null,
  pendingApprovals,
})

const rankOf = (row: RunRow, parked: ReadonlySet<string>): RailRow['rank'] => {
  if (row.pendingApprovals > 0) return 'pending'
  return parked.has(row.id) ? 'parked' : 'rest'
}

const ORDER = { pending: 0, parked: 1, rest: 2 } as const

export function railRows(
  runs: readonly RunRow[],
  approvals: readonly PendingRow[],
  parked: readonly ParkedRow[],
): readonly RailRow[] {
  const byId = new Map(runs.map((row) => [row.id, row]))
  for (const { runId } of approvals) {
    const row = byId.get(runId) ?? stub(runId, 'waiting', 0)
    byId.set(runId, { ...row, pendingApprovals: Math.max(row.pendingApprovals, 1) })
  }
  for (const { runId } of parked) byId.set(runId, byId.get(runId) ?? stub(runId, 'parked', 0))
  const parkedIds = new Set(parked.map(({ runId }) => runId))
  return [...byId.values()]
    .map((row) => ({ ...row, rank: rankOf(row, parkedIds) }))
    .sort((a, b) => ORDER[a.rank] - ORDER[b.rank])
}
