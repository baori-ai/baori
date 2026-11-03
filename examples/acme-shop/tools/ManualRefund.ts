import { Tool, type In } from 'baori'

import { RefundOutcome, RefundRequest } from '../schemas/refund-outcome.js'
import { payments } from '../systems/payments.js'

export class ManualRefund extends Tool {
  override readonly title = 'Queue a manual refund'
  override readonly access = 'write'
  override readonly unique = ['orderId']
  override readonly input = RefundRequest
  override readonly output = RefundOutcome

  override run({ orderId, amount }: In<this>): RefundOutcome {
    return payments.queue(orderId, amount)
  }
}
