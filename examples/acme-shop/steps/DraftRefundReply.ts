import { z } from 'zod'

import { AiStep } from 'baori'

import { Reply } from '../schemas/reply.js'

export class DraftRefundReply extends AiStep {
  override readonly key = 'reply'
  override readonly title = 'Draft the reply'
  override readonly input = z.object({
    name: z.string().meta({ dataClass: 'personal' }),
    orderId: z.string(),
    amount: z.number(),
  })
  override readonly output = Reply
}
