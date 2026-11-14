import { Tool, type In } from 'baori'

import { RefundOutcome, RefundRequest } from '../schemas/RefundOutcome.js'
import type { Payments } from '../../fakes/payments.js'

export class ManualRefund extends Tool {
  static readonly connection = 'payments'
  readonly title = 'Queue a manual refund'
  readonly access = 'write'
  readonly unique = ['orderId']
  readonly input = RefundRequest
  readonly output = RefundOutcome

  run({ orderId, amount }: In<this>): Promise<RefundOutcome> {
    return this.connection<Payments>('payments').queue(orderId, amount)
  }
}
