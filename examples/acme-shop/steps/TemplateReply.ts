import { CodeStep } from 'baori'

import { Reply } from '../schemas/reply.js'

interface Facts {
  readonly name: string | undefined
  readonly orderId: string
  readonly amount: number
}

export class TemplateReply extends CodeStep {
  override readonly title = 'Use the template reply'
  override readonly output = Reply

  override run({ name, orderId, amount }: Facts): { text: string } {
    const greeting = name === undefined ? 'Hello' : `Hello ${name}`
    return { text: `${greeting}, we refunded ${String(amount)} EUR for order ${orderId}.` }
  }
}
