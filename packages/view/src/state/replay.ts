import type { RunStatus } from './run-state.js'
import type { ViewState } from './view-state.js'

export const liveCardRun = (state: string, pendingApprovals: number): boolean =>
  pendingApprovals > 0 || state === 'waiting' || state === 'parked' || state === 'running'

/** How a run ends, as opposed to one that goes on, waits its turn or never began. */
const ENDED: ReadonlySet<RunStatus> = new Set<RunStatus>(['completed', 'failed', 'stopped'])

/** Whether the run on screen has ended and can be replayed: never a replay, and never the run of a story file. */
export const replayOffered = ({ runId, replay, mode, run }: ViewState): boolean =>
  runId !== undefined && !replay && mode !== 'story' && ENDED.has(run.status)

/** The run a page address names with ?run=, as an approval card's link gives it. */
export const runAsked = (search: string): string | undefined => {
  const run = new URLSearchParams(search).get('run')
  return run === null || run === '' ? undefined : run
}

interface Openable {
  readonly id: string
  readonly state: string
  readonly pendingApprovals: number
}

/** The run that opens on load: the one the address names, else a live one, else a story's first run. */
export const runToOpen = <Row extends Openable>(
  rows: readonly Row[],
  mode: string | undefined,
  asked: string | undefined,
): Row | undefined =>
  rows.find((row) => row.id === asked) ??
  rows.find((row) => liveCardRun(row.state, row.pendingApprovals)) ??
  (mode === 'story' ? rows[0] : undefined)
