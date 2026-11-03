import { pathToFileURL } from 'node:url'

import { Agent } from '../../steps/Agent.js'
import { evaluate } from './evaluate.js'
import type { Outcome, Problem } from './outcome.js'
import { problemOf } from './purity.js'
import { agentSlots, type Slot } from './slots.js'

/** What the parent asks the child to evaluate. */
export interface ChildRequest {
  readonly file: string
  readonly name: string
}

const settle = (): Promise<void> => new Promise((resolve) => setImmediate(resolve))

/** A flow that cannot be built gives no slots; the parent builds it again and says why. */
function slotsOf(agent: Agent): Slot[] {
  try {
    return agentSlots(agent)
  } catch {
    return []
  }
}

async function evaluateAll(agent: Agent): Promise<Record<string, Outcome>> {
  const outcomes: Record<string, Outcome> = {}
  const late: Problem[] = []
  const catchLate = (error: unknown): void => {
    late.push(problemOf(error))
  }
  process.on('uncaughtException', catchLate)
  process.on('unhandledRejection', catchLate)
  for (const slot of slotsOf(agent)) {
    late.length = 0
    const outcome = evaluate(slot.fn)
    await settle()
    const [problem] = late
    outcomes[slot.ref] = problem === undefined ? outcome : { problem }
  }
  process.off('uncaughtException', catchLate)
  process.off('unhandledRejection', catchLate)
  return outcomes
}

/** The child's work: load the agent, evaluate every slot, return the outcomes as JSON. */
export async function runChild(request: ChildRequest): Promise<string> {
  const loaded = (await import(pathToFileURL(request.file).href)) as Record<string, unknown>
  const cls = loaded[request.name]
  const agent: unknown = typeof cls === 'function' ? Reflect.construct(cls, []) : undefined
  if (!(agent instanceof Agent)) return JSON.stringify({})
  return JSON.stringify(await evaluateAll(agent))
}
