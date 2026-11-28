import { z } from 'zod'

import { AiStep } from 'baori'

import { Cited } from '../schemas/Cited.js'
import { Reply } from '../schemas/Reply.js'

export class DraftTriageReply extends AiStep {
  readonly key = 'reply'
  readonly title = 'Answer from the shop policies'
  readonly input = z.strictObject({
    orderId: z.string(),
    status: z.string(),
    contacts: z.number(),
    policies: z.array(Cited),
  })
  readonly output = Reply
}
