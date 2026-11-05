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

/** Answers an AI step from its fake, at no cost: the worker never calls a model. */
export async function answerFake(index: PathIndex, body: Fields): Promise<Fields> {
  const slot = stepOf(index, body)
  const { instance } = slot
  if (!(instance instanceof AiStep)) throw new Stated(`${slot.path} is not an AI step.`, false)
  const name = instance.constructor.name
  const fake = fakeOf('ai', name)
  if (fake === undefined) throw noFake(name, slot)
  const result = await checked(instance.output, await answerOf(fake, body.input))
  if (!result.valid)
    throw new Stated(`The AI.fake of ${name} breaks its output: ${result.why}`, false)
  return { output: result.value, cost: { tokensIn: 0, tokensOut: 0 } }
}
