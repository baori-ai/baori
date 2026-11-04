import { Tool, type In, type Operation } from 'baori'

import { RefundOutcome, RefundRequest } from '../schemas/refund-outcome.js'
import { payments } from '../systems/payments.js'

export class IssueRefund extends Tool {
  override readonly key = 'refund'
  override readonly title = 'Issue the refund'
  override readonly access = 'write'
  override readonly risk = 'high'
  override readonly input = RefundRequest
  override readonly output = RefundOutcome

  override run({ orderId, amount }: In<this>): RefundOutcome {
    return payments.refund(orderId, amount)
  }

  override reconcile(op: Operation): RefundOutcome | undefined {
    return payments.find(op.id)
  }
}
