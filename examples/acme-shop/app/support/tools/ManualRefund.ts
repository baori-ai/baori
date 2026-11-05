import { Tool, type In } from 'baori'

import { RefundOutcome, RefundRequest } from '../schemas/RefundOutcome.js'
import { payments } from '../../fakes/payments.js'

export class ManualRefund extends Tool {
  readonly title = 'Queue a manual refund'
  readonly access = 'write'
  readonly unique = ['orderId']
  readonly input = RefundRequest
  readonly output = RefundOutcome

  run({ orderId, amount }: In<this>): RefundOutcome {
    return payments.queue(orderId, amount)
  }
}
