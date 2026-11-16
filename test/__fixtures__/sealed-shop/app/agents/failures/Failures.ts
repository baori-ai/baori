import { z } from 'zod'
import { Agent, AiStep, type AgentFlow } from 'baori'

import { BadOutput, Exits, Fails, FailsWriting, Stalls } from '../../tools/shop.js'

export class NoFake extends AiStep {
  override readonly input = z.strictObject({})
  override readonly output = z.object({ text: z.string() })
}

export default class Failures extends Agent {
  override readonly input = z.strictObject({
    vip: z.boolean().optional(),
    deep: z.object({ a: z.boolean() }).optional(),
  })
  override readonly output = z.object({})

  override flow(): AgentFlow {
    return this.step(Fails)
      .when('it gives no boolean', (c) => c.input.vip)
      .step(FailsWriting)
      .when('it throws', (c) => (c.input.deep as { a: boolean }).a)
      .step(BadOutput)
      .step(NoFake)
      .step(Stalls)
      .step(Exits)
  }
}
