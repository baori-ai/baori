import { z } from 'zod'

import { AiStep } from 'baori'

import { Cited } from '../schemas/Cited.js'
import { Reply } from '../schemas/Reply.js'

export class DraftRefundReply extends AiStep {
  readonly key = 'reply'
  readonly title = 'Draft the reply'
  readonly input = z.strictObject({
    name: z.string().meta({ dataClass: 'personal' }),
    orderId: z.string(),
    amount: z.number(),
    contacts: z.number(),
    policies: z.array(Cited),
  })
  readonly output = Reply
}
