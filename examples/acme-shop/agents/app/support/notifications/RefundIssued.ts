import { Notification } from 'baori'

import type { Order } from '../../schemas/Order.js'
import type { RefundOutcome } from '../schemas/RefundOutcome.js'

interface Done {
  readonly order: Order
  readonly refund: RefundOutcome
}

export class RefundIssued extends Notification {
  readonly title = 'Tell the team'

  message(c: Done): string {
    return `Order ${c.order.id}: refunded ${String(c.refund.amount)} EUR`
  }
}
