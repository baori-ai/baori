import { Approval } from 'baori'

import type { Customer } from '../../schemas/Customer.js'
import type { Order } from '../../schemas/Order.js'

interface Seen {
  readonly order: Order
  readonly customer: Customer | undefined
}

export class LargeRefund extends Approval {
  readonly key = 'largeRefund'

  show(c: Seen): {
    orderNumber: string
    amount: number
    customerName: string | undefined
  } {
    return { orderNumber: c.order.id, amount: c.order.total, customerName: c.customer?.name }
  }
}
