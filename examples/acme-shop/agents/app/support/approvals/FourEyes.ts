import { Approval } from 'baori'

import type { Customer } from '../../schemas/Customer.js'
import type { Order } from '../../schemas/Order.js'

interface Seen {
  readonly order: Order
  readonly customer: Customer | undefined
}

export class FourEyes extends Approval {
  show(c: Seen): { orderNumber: string; total: number; customerName: string | undefined } {
    return { orderNumber: c.order.id, total: c.order.total, customerName: c.customer?.name }
  }
}
