import { Knowledge } from '../../../knowledge/Knowledge.js'
import { Memory } from '../../../memory/Memory.js'
import { AiStep } from '../../../steps/AiStep.js'
import { answerOf, fakeOf } from '../../../testing/registry.js'
import type { Fields } from '../../messages.js'
import { Stated } from '../failures.js'
import type { PathIndex, StepSlot } from '../path-index.js'
import { checked } from '../validate.js'
import { stepOf } from './request.js'

function noFake(name: string, { inside }: StepSlot): Stated {
  const within =
    inside === undefined
      ? ''
      : ` It sits in the sub-agent ${inside}, and Agent.fake does not cover it.`
  return new Stated(`There is no AI.fake for ${name}.${within} Register one in app/fakes.`, false)
}

const free = { tokensIn: 0, tokensOut: 0 }

/** The records a Memory.fake seeds the guard's session store with; none when the memory has no fake. */
function seedsOf(memory: Memory): Fields {
  const fake = fakeOf('memory', memory.constructor.name)
  return { output: fake === undefined ? { records: {} } : fake.answer, cost: free }
}

/** The sample documents a Knowledge.fake gives the guard for a set's connection sources; none without one. */
function documentsOf(set: Knowledge): Fields {
  const fake = fakeOf('knowledge', set.constructor.name)
  return { output: fake === undefined ? { documents: {} } : fake.answer, cost: free }
}

/** Answers an AI step from its fake, at no cost: the worker never calls a model. */
export async function answerFake(index: PathIndex, body: Fields): Promise<Fields> {
  const slot = stepOf(index, body)
  const { instance } = slot
  if (instance instanceof Memory) return seedsOf(instance)
  if (instance instanceof Knowledge) return documentsOf(instance)
  if (!(instance instanceof AiStep)) throw new Stated(`${slot.path} is not an AI step.`, false)
  const name = instance.constructor.name
  const fake = fakeOf('ai', name)
  if (fake === undefined) throw noFake(name, slot)
  const result = await checked(instance.output, await answerOf(fake, body.input))
  if (!result.valid)
    throw new Stated(`The AI.fake of ${name} breaks its output: ${result.why}`, false)
  return { output: result.value, cost: free }
}
