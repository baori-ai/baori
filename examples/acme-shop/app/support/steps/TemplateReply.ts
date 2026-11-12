import { CodeStep } from 'baori'

import { Reply } from '../schemas/Reply.js'

interface Facts {
  readonly name: string | undefined
  readonly orderId: string
  readonly amount: number
  readonly contacts?: number
}

export class TemplateReply extends CodeStep {
  readonly title = 'Use the template reply'
  readonly output = Reply

  run({ name, orderId, amount, contacts = 0 }: Facts): { text: string } {
    const greeting = name === undefined ? 'Hello' : `Hello ${name}`
    const sorry = contacts > 0 ? ' Sorry you had to write again.' : ''
    return { text: `${greeting}, we refunded ${String(amount)} EUR for order ${orderId}.${sorry}` }
  }
}
