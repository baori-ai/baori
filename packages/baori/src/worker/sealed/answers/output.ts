import { answerOf, fakeOf } from '../../../testing/registry.js'
import type { Fields } from '../../messages.js'
import { fillByName } from '../by-name.js'
import type { AgentSlot, PathIndex } from '../path-index.js'
import { agentOf, contextOf, readPure } from './request.js'

function byMapping({ output, plan }: AgentSlot, path: string, context: object): unknown {
  const fn = output ?? ((c: never) => fillByName(plan.output, plan.outputReads ?? [], c))
  return readPure(path, fn, context).value
}

/** An agent's output: from its fake, else its .output mapping, else filled by name. */
export async function answerOutput(index: PathIndex, body: Fields): Promise<Fields> {
  const slot = agentOf(index, body)
  const context = contextOf(body)
  const fake = fakeOf('agent', slot.agent.constructor.name)
  const path = typeof body.path === 'string' && body.path !== '' ? body.path : slot.plan.agent
  const output =
    fake === undefined
      ? byMapping(slot, path, context)
      : await answerOf(fake, Reflect.get(context, 'input'))
  return { output }
}
