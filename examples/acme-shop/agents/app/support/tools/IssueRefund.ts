import { Tool, type In, type Operation } from 'baori'

import { RefundOutcome, RefundRequest } from '../schemas/RefundOutcome.js'
import type { Payments } from '../../fakes/payments.js'

export class IssueRefund extends Tool {
  static readonly connection = 'payments'
  readonly key = 'refund'
  readonly title = 'Issue the refund'
  readonly access = 'write'
  readonly risk = 'high'
  readonly input = RefundRequest
  readonly output = RefundOutcome

  run({ orderId, amount }: In<this>): Promise<RefundOutcome> {
    return this.connection<Payments>('payments').refund(orderId, amount)
  }

  reconcile(op: Operation): Promise<RefundOutcome | undefined> {
    return this.connection<Payments>('payments').find(op.id)
  }
}
