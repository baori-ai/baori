import { approvalAfterWrite, approvalWithoutWrite } from '../errors/flow.js'
import type { Where } from '../errors/where.js'
import type { Fields } from './scope.js'
import type { Line } from './unit.js'

interface Placed {
  readonly step: Fields
  readonly where: Where
}

function placed(lines: readonly Line[], steps: readonly Fields[]): Placed[] {
  return lines.flatMap((line, index) => {
    const step = steps[index] ?? {}
    const inner = Array.isArray(step.steps) ? (step.steps as Fields[]) : []
    return [{ step, where: line.where }, ...placed(line.entries, inner)]
  })
}

function bindsOf(items: readonly Placed[]): Map<string, string> {
  const binds = new Map<string, string>()
  const seen = new Set<string>()
  let pending: Placed[] = []
  for (const item of items) {
    const { kind, access, approval } = item.step
    if (kind === 'approval') {
      pending = [...pending, item]
      seen.add(item.where.key)
    }
    if (kind !== 'tool' || access !== 'write') continue
    if (typeof approval === 'string' && !seen.has(approval)) {
      throw approvalAfterWrite(item.where, approval)
    }
    for (const waiting of pending) binds.set(waiting.where.key, item.where.key)
    pending = []
  }
  const [unbound] = pending
  if (unbound !== undefined) throw approvalWithoutWrite(unbound.where)
  return binds
}

/** Each approval binds the next write after it; a write's named approval must come before it. */
export function bindApprovals(lines: readonly Line[], steps: readonly Fields[]): Fields[] {
  const binds = bindsOf(placed(lines, steps))
  return steps.map((step) =>
    step.kind === 'approval' ? { ...step, binds: binds.get(String(step.id)) } : step,
  )
}
