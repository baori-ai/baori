import { Approval } from 'baori'

import type { Customer } from '../schemas/customer.js'
import type { Order } from '../schemas/order.js'

interface Seen {
  readonly order: Order
  readonly customer: Customer | undefined
}

export class FourEyes extends Approval {
  override show(c: Seen): { orderNumber: string; total: number; customerName: string | undefined } {
    return { orderNumber: c.order.id, total: c.order.total, customerName: c.customer?.name }
  }
}
