import { z } from 'zod'

import { Agent, type AgentFlow, AiStep } from '../../../../src/index.js'
import { TagOrder } from '../app/tools/TagOrder.js'

/** An AI step whose input has a defaulted field. */
export class Sort extends AiStep {
  override readonly input = z.strictObject({
    orderId: z.string(),
    tone: z.string().default('plain'),
  })
  override readonly output = z.object({ a: z.string() })
}

/** An agent whose input, tool input and AI step input each have a defaulted field (RL-d010). */
export class Defaulted extends Agent {
  override readonly input = z.strictObject({ orderId: z.string(), note: z.string().default('') })
  override readonly output = z.object({ tag: z.object({ tag: z.string().default('seen') }) })
  override flow(): AgentFlow {
    return this.step(TagOrder).step(Sort)
  }
}
