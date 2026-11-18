import { controlTable } from '@baori/contract/controls'

import { stringOf, type Value } from '../reduce-approval.js'
import { firstLine, type RunState } from '../run-state.js'

const undone: Readonly<Record<string, string>> = {
  release: 'released the run',
  cancel: 'cancelled the run',
}

const said = (action: string): string => {
  const row = controlTable.rows.find((found) => found.action === action)
  if (row === undefined) return undone[action] ?? action
  return row.action === 'emergencyStop' ? `applied ${row.name}: held` : `applied ${row.name}`
}

/** A control reached the run: Emergency stop holds it, Stop or a cancel ends it, a release resumes it. */
export const controlApplied = (run: RunState, value: Value): RunState => {
  const action = stringOf(value, 'action') ?? ''
  const reason = stringOf(value, 'reason')
  const sentence = `${stringOf(value, 'who') ?? 'the operator'} ${said(action)}`
  return {
    ...run,
    ...(action === 'emergencyStop' ? { status: 'held' as const } : {}),
    ...(action === 'release' ? { status: 'running' as const } : {}),
    sentence: firstLine(reason === undefined ? sentence : `${sentence}: ${reason}`),
  }
}
