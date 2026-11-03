import { Notification } from 'baori'

import type { Order } from '../schemas/order.js'
import type { RefundOutcome } from '../schemas/refund-outcome.js'

interface Done {
  readonly order: Order
  readonly refund: RefundOutcome
}

export class RefundIssued extends Notification {
  override readonly title = 'Tell the team'

  override message(c: Done): string {
    return `Order ${c.order.id}: refunded ${String(c.refund.amount)} EUR`
  }
}
