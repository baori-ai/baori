import { z } from 'zod'

import { AiStep } from 'baori'

export class ClassifyTicket extends AiStep {
  override readonly key = 'type'
  override readonly title = 'Classify the ticket'
  override readonly prompt = 'prompts/classify-ticket.md'
  override readonly input = z.object({
    subject: z.string(),
    body: z.string().meta({ dataClass: 'personal' }),
  })
  override readonly output = z.object({ type: z.enum(['refund', 'question', 'complaint']) })
}
