import { z } from 'zod'

import { AiStep } from 'baori'

export class ClassifyTicket extends AiStep {
  readonly key = 'type'
  readonly title = 'Classify the ticket'
  readonly prompt = 'prompts/classify-ticket.md'
  readonly input = z.strictObject({
    subject: z.string(),
    body: z.string().meta({ dataClass: 'personal' }),
  })
  readonly output = z.object({ type: z.enum(['refund', 'question', 'complaint']) })
}
