import { Tool, type In, type Operation } from 'baori'

import { RefundOutcome, RefundRequest } from '../schemas/RefundOutcome.js'
import { payments } from '../../fakes/payments.js'

export class IssueRefund extends Tool {
  readonly key = 'refund'
  readonly title = 'Issue the refund'
  readonly access = 'write'
  readonly risk = 'high'
  readonly input = RefundRequest
  readonly output = RefundOutcome

  run({ orderId, amount }: In<this>): RefundOutcome {
    return payments.refund(orderId, amount)
  }

  reconcile(op: Operation): RefundOutcome | undefined {
    return payments.find(op.id)
  }
}
