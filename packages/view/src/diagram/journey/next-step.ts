import type { Plan } from '@baori/contract'

import type { RunState } from '../../state/run-state.js'

const FINISHED = new Set(['completed', 'stopped', 'failed'])
const MOVED_ON = new Set(['done', 'skipped'])

/** The one top-level step that comes next, while the run has started and not finished. */
export const nextPath = (plan: Plan, run: RunState): string | undefined => {
  if (run.status === 'idle' || FINISHED.has(run.status)) return undefined
  const tops = plan.steps.map(({ id }) => id)
  const last = tops.flatMap((id) => run.steps[id] ?? []).at(-1)
  if (last === undefined) return tops[0]
  return MOVED_ON.has(last.status) ? tops[tops.indexOf(last.path) + 1] : undefined
}
